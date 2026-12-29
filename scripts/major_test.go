//go:build ignore

package main

import "testing"

const root = "github.com/o/r"

func renames() (map[string]string, []string) {
	return map[string]string{
		root:          root + "/v2",
		root + "/sub": root + "/sub/v2",
	}, []string{root + "/sub", root}
}

func TestGoSource(t *testing.T) {
	names, old := renames()
	src := "package p\n" +
		"// \"github.com/o/r\" in a comment stays\n" +
		"import (\n\t\"github.com/o/r\"\n\t\"github.com/o/r/pkg\"\n\t\"github.com/o/r/sub/x\"\n\t\"github.com/o/rest\"\n)\n" +
		"const id = \"github.com/o/r.Type\"\n" +
		"const gen = `import \"github.com/o/r/setup\"`\n"
	want := "package p\n" +
		"// \"github.com/o/r\" in a comment stays\n" +
		"import (\n\t\"github.com/o/r/v2\"\n\t\"github.com/o/r/v2/pkg\"\n\t\"github.com/o/r/sub/v2/x\"\n\t\"github.com/o/rest\"\n)\n" +
		"const id = \"github.com/o/r/v2.Type\"\n" +
		"const gen = `import \"github.com/o/r/v2/setup\"`\n"

	got := goSource([]byte(src), old, names)
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if again := goSource(got, old, names); string(again) != want {
		t.Fatalf("renaming twice changed the result:\n%s", again)
	}
}

func TestGoMod(t *testing.T) {
	names, _ := renames()
	src := "module github.com/o/r/sub\n\nrequire github.com/o/r v0.3.0\n\n" +
		"require (\n\tgithub.com/o/r v0.3.0 // indirect\n\tgithub.com/o/rest v1.0.0\n)\n\n" +
		"replace github.com/o/r => ../\n"
	want := "module github.com/o/r/sub/v2\n\nrequire github.com/o/r/v2 v2.0.0\n\n" +
		"require (\n\tgithub.com/o/r/v2 v2.0.0 // indirect\n\tgithub.com/o/rest v1.0.0\n)\n\n" +
		"replace github.com/o/r/v2 => ../\n"
	if got := goMod([]byte(src), names, 2); string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
