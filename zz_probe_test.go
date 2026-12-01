package crushdata

import (
	"os"
	"context"
	"fmt"
	"sort"
	"testing"
)

func TestZZProbe(t *testing.T) {
	root := os.Getenv("REG")
	if root == "" {
		t.Skip()
	}
	projects, err := DiscoverProjects(context.Background(), DiscoverOptions{GlobalDataDir: root})
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]int{}
	kinds := map[string]int{}
	modelNames := 0
	ctx := context.Background()
	count, seen := 0, 0
	for _, project := range projects[:min(40, len(projects))] {
		count++
		_ = count
		db, err := Open(project.DataDir)
		if err != nil {
			continue
		}
		list, err := db.Sessions(ctx, SessionFilter{})
		if err != nil {
			continue
		}
		for _, session := range list {
			for message, err := range db.IterMessages(ctx, session.ID) {
				if err != nil {
					break
				}
				seen++
				if seen > 400000 {
					break
				}
				if message.ModelName != "" {
					modelNames++
				}
				for _, part := range message.Parts {
					switch typed := part.(type) {
					case SubAgentReportPart:
						kinds["report_"+fmt.Sprint(typed.Failed)+"_"+fmt.Sprint(typed.Model != "")]++
					case TextPart:
						if typed.Context != "" {
							kinds["text_context"]++
						}
						if typed.Hidden {
							kinds["text_hidden"]++
						}
					case ToolCallPart:
						if typed.StartedAtMs != 0 {
							kinds["call_started"]++
						}
					case ToolResultPart:
						if typed.FinishedAtMs != 0 {
							kinds["result_finished"]++
						}
					case UnknownPart:
						keys[typed.Type]++
					}
				}
			}
		}
		_ = db.Close()
	}
	var names []string
	for key, count := range kinds {
		names = append(names, fmt.Sprintf("%s=%d", key, count))
	}
	for key, count := range keys {
		names = append(names, fmt.Sprintf("unknown:%s=%d", key, count))
	}
	sort.Strings(names)
	fmt.Println("KINDS", names, "modelNames", modelNames)
}
