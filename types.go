package crushdata

import (
	"encoding/json/jsontext"
	"time"
)

// Project is one entry from the Crush project registry: a working directory
// (Path), the data directory that holds its sessions (DataDir), and when
// Crush last used it (LastAccessed). The JSON tags mirror the registry's
// on-disk shape so a []Project decodes projects.json directly.
//
// The registry can map many working directories to the same DataDir (for
// example, a parent directory and all its subprojects can share one data
// directory). [DiscoverProjects] de-duplicates such entries down to one
// Project per DataDir, keeping the most recently accessed Path.
type Project struct {
	Path         string    `json:"path"`
	DataDir      string    `json:"data_dir"`
	LastAccessed time.Time `json:"last_accessed"`
}

// Session is one row of the sessions table: a conversation with an agent,
// either a root session started by a user or an auxiliary session spawned by
// the agent tool (ParentSessionID != ""). The Todos field carries the raw
// JSON of the Todos column (json.RawMessage) so callers decode it into
// whatever shape their Crush version writes; it is nil when the column is
// NULL. [DecodeTodos] decodes it into the typed [Todo] shape Crush writes
// today while tolerating future drift.
type Session struct {
	ID               string
	Title            string
	ParentSessionID  string
	MessageCount     int
	PromptTokens     int64
	CompletionTokens int64
	CostUSD          float64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Todos            jsontext.Value

	// SummaryMessageID identifies the message that carries this session's
	// context summary (written when Crush compacts a session); "" when the
	// session has no summary or the database predates the column. That
	// message is a normal messages row with [Message.IsSummaryMessage] set.
	SummaryMessageID string

	// Channel records which surface the session was created through (the
	// sessions.channel column Crush added in v0.97.0, e.g. "cli"); "" when
	// the database predates the column or the row leaves it NULL. Upstream
	// treats NULL as its implicit default surface.
	Channel string
}

// Role is the author of a message. Crush currently writes "user",
// "assistant", and "tool"; unknown values are preserved as-is so a Crush
// release adding a role never breaks reads.
type Role string

// The roles Crush writes today.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// MessageRowID is a message's cursor: its rowid in the messages table, the
// position Crush appended the row at. It is unique within a database and
// monotonic, which makes it both the tiebreak for insertion order (created_at
// holds whole seconds and ties constantly) and the keyset [DB.MessagesSince]
// reads pages from.
//
// It is a distinct type rather than a plain int64 so a cursor cannot be
// confused with the other int64s in this API — a timestamp, a count, a
// session's aggregates. Substituting a created_at value for a rowid is the
// failure this type makes a compile error: such a cursor compares against a
// column holding numbers five orders of magnitude larger, so every read
// either skips everything or repeats everything, and until it is noticed the
// rows in between are never read at all.
type MessageRowID int64

// Message is one row of the messages table with its parts JSON decoded into
// typed [Part] values. Parts is nil when the stored JSON is empty or wholly
// unparseable — a corrupted message never fails the read, mirroring how
// tolerant readers must behave against a drifting schema. A single
// malformed part instead decodes as [UnknownPart] with its raw payload,
// keeping the well-formed siblings. Use [DecodeParts] directly for strict
// all-or-nothing decoding.
type Message struct {
	ID        string
	SessionID string
	Role      Role
	Parts     []Part
	Model     string
	Provider  string

	// ModelName is the resolved display name of the model at the time the
	// message was created (the messages.model_name column Crush added in
	// v0.101.0), so a friendly name survives a model rename or removal.
	// Databases that predate the column read "".
	ModelName string

	// RowID is the row's position in the session's insertion order
	// (messages.rowid): unique within a database, monotonic as Crush
	// appends rows, and the cursor [DB.MessagesSince] resumes from. It is
	// the value a consumer persists after handling a row, because every
	// message read is ordered by this same column. Messages is an
	// ordinary rowid table in every Crush release, so this is never
	// absent, unlike the option-gated columns above.
	RowID MessageRowID

	// IsSummaryMessage marks rows Crush wrote when compacting a session's
	// context into a replacement summary: rare (roughly 0.1% of message
	// rows on real databases), one per compaction, carrying real content
	// and model attribution. Databases that predate the column report
	// false. They are returned like any other row; see [DB.Messages].
	IsSummaryMessage bool

	// PrismModelID and PrismModelName identify the Prism model that served
	// this message, and PrismHypercreditSavings / PrismDollarSavings the
	// savings it reported. Upstream (v0.93.1+) sets them on Hyper turns
	// served through a Prism model, from the X-Prism-* response headers;
	// every other message leaves all four NULL. The database predating the
	// columns, an absent column value, and a genuine zero all read as the
	// zero value — the codebase convention for nullable columns, matching
	// Model/Provider/FinishedAt.
	PrismModelID            string
	PrismModelName          string
	PrismHypercreditSavings float64
	PrismDollarSavings      float64

	// CreatedAt and UpdatedAt are the row's creation and last-write times;
	// both ride the initial messages schema, so every database has them.
	// Upstream keeps UpdatedAt fresh with an AFTER UPDATE trigger.
	CreatedAt time.Time
	UpdatedAt time.Time

	FinishedAt time.Time
}

// AgentNode is one session in an [AgentGraph].
type AgentNode struct {
	Session  Session
	ParentID string // parent session ID; "" for the root node
	Depth    int    // 0 for the root, 1 for its children, and so on
}

// AgentGraph is the subagent tree below (and including) a root session,
// built from the parent_session_id column. When the database predates that
// column the graph degrades to the root node alone.
type AgentGraph struct {
	Root  AgentNode
	Nodes []AgentNode // preorder: root first, then each subtree by created_at
}

// Stats aggregates a day of activity. The zero value means "no activity".
//
// Counts mirror the session table's own aggregates: MessageCount sums the
// sessions.message_count column, not a live count of message rows, and token
// and cost sums come from the per-session columns. [Stats.ModelBreakdown]
// is the only member that joins messages (to learn which model each session
// ran) and therefore counts message rows directly.
type Stats struct {
	SessionCount     int
	MessageCount     int
	PromptTokens     int64
	CompletionTokens int64
	CostUSD          float64
	Models           []string
	Providers        []string

	// SessionTitles lists the non-NULL titles of the selected sessions,
	// most messages first, capped at 20 entries — sessions beyond the cap
	// are silently omitted (the parity SQL's LIMIT 20).
	SessionTitles []string

	HourHistogram [24]int

	// ModelBreakdown aggregates the selected sessions per model, capped at
	// the 20 highest-cost models — models beyond the cap are silently
	// omitted (the parity SQL's LIMIT 20).
	ModelBreakdown []ModelStat
}

// ModelStat is one model's share of a day's activity. See [Stats] for the
// count semantics.
type ModelStat struct {
	Model            string
	SessionCount     int
	MessageCount     int
	PromptTokens     int64
	CompletionTokens int64
	CostUSD          float64
}
