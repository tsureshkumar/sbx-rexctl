package sbx

import "testing"

func TestParseListOutputJSONArray(t *testing.T) {
	raw := []byte(`[{"name":"rex-ws-alpha","status":"running"},{"name":"rex-ws-beta","status":"stopped"}]`)
	items, err := ParseListOutput(raw)
	if err != nil {
		t.Fatalf("ParseListOutput() error = %v", err)
	}
	if len(items) != 2 || items[0].Name != "rex-ws-alpha" || items[0].Status != "running" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestParseListOutputNDJSON(t *testing.T) {
	raw := []byte("{\"name\":\"rex-a\",\"status\":\"running\"}\n{\"name\":\"rex-b\",\"status\":\"stopped\"}\n")
	items, err := ParseListOutput(raw)
	if err != nil {
		t.Fatalf("ParseListOutput() error = %v", err)
	}
	if len(items) != 2 || items[1].Name != "rex-b" || items[1].Status != "stopped" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestParseListOutputTable(t *testing.T) {
	raw := []byte("NAME          STATUS    TEMPLATE\nrex-ws-alpha  Running   sbx-rex-pi\n")
	items, err := ParseListOutput(raw)
	if err != nil {
		t.Fatalf("ParseListOutput() error = %v", err)
	}
	if len(items) != 1 || items[0].Name != "rex-ws-alpha" || items[0].Status != "running" {
		t.Fatalf("unexpected items: %+v", items)
	}
}
