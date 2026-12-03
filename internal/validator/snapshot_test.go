package validator

import (
	"os"
	"reflect"
	"testing"
)

func TestValidateContent_UsesCapturedBytesWithSameRules(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		file     string
		content  string
		reserved bool
		wantCode string
	}{
		{name: "valid document", file: "guide.md", content: "---\ntype: Guide\ntitle: Example\ndescription: Example\ntags: [one, two]\n---\n"},
		{name: "unknown type", file: "guide.md", content: "---\ntype: Undeclared\ntitle: Example\ndescription: Example\ntags: [one, two]\n---\n", wantCode: "W3"},
		{name: "missing type", file: "guide.md", content: "---\ntitle: Example\n---\n", wantCode: "E2"},
		{name: "malformed YAML", file: "guide.md", content: "---\ntype: [\n---\n", wantCode: "E2"},
		{name: "valid index", file: "index.md", content: "# Index\n", reserved: true},
		{name: "invalid log", file: "log.md", content: "# Log\n", reserved: true, wantCode: "E3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := writeFile(t, t.TempDir(), tc.file, tc.content)
			var want []Finding
			var err error
			if tc.reserved {
				want, err = ValidateReserved(path, tc.file)
			} else {
				want, err = ValidateDoc(path, []string{"Guide"})
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			var got []Finding
			if tc.reserved {
				got, err = ValidateReservedContent(path, tc.file, []byte(tc.content))
			} else {
				got, err = ValidateDocContent(path, []byte(tc.content), []string{"Guide"})
			}
			if err != nil {
				t.Fatalf("content validation read missing file: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("snapshot findings differ: got=%+v, want=%+v", got, want)
			}
			if tc.wantCode != "" && !hasCode(got, tc.wantCode) {
				t.Errorf("expected %s, got %v", tc.wantCode, got)
			}
			if tc.wantCode == "" && len(got) != 0 {
				t.Errorf("valid content has findings: %v", got)
			}
		})
	}
}
