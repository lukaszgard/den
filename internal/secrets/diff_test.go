package secrets

import (
	"fmt"
	"strings"
	"testing"
)

// doc flattens a JSON document, as sops' output is.
func doc(t *testing.T, js string) []Field {
	t.Helper()
	f, err := FlattenJSON([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// marked writes Diff's result one field a line: the mark, the key, the
// value, and for a changed one the base's value before it.
func marked(fields []Field, marks []Mark) string {
	sign := map[Change]string{Same: " ", Added: "+", Changed: "~", Removed: "-"}
	var b strings.Builder
	for i, f := range fields {
		v := f.Value
		if marks[i].Change == Changed {
			v = marks[i].Was + "->" + v
		} else if marks[i].Was != "" {
			v += " (was set on a " + sign[marks[i].Change] + " field)"
		}
		fmt.Fprintf(&b, "%s %s=%s\n", sign[marks[i].Change], f.Key, v)
	}
	return b.String()
}

func TestDiff(t *testing.T) {
	for _, tc := range []struct {
		name, base, branch, want string
	}{
		{"identical", `{"a":"1","b":"2"}`, `{"a":"1","b":"2"}`, "  a=1\n  b=2\n"},
		{"added, changed, removed",
			`{"user":"app","password":"old","legacy":"x"}`,
			`{"user":"app","password":"new","token":"t"}`,
			"  user=app\n~ password=old->new\n- legacy=x\n+ token=t\n"},
		{"nested: a removed key stays under its parent",
			`{"db":{"user":"app","old":"o","password":"p"},"api":{"token":"t"}}`,
			`{"db":{"user":"app","password":"p"},"api":{"token":"t","url":"u"}}`,
			"  db.user=app\n- db.old=o\n  db.password=p\n  api.token=t\n+ api.url=u\n"},
		{"the first child removed goes before its next sibling",
			`{"x":"1","db":{"old":"o","user":"app"}}`,
			`{"x":"1","db":{"user":"app"}}`,
			"  x=1\n- db.old=o\n  db.user=app\n"},
		{"a whole parent removed, in order, after what it followed",
			`{"a":"1","db":{"user":"u","password":"p"},"z":"9"}`,
			`{"a":"1","z":"9"}`,
			"  a=1\n- db.user=u\n- db.password=p\n  z=9\n"},
		{"a removed key after a nested sibling keeps that sibling whole",
			`{"db":{"pool":{"size":"5"},"old":"o"}}`,
			`{"db":{"pool":{"size":"5","max":"9"}}}`,
			"  db.pool.size=5\n+ db.pool.max=9\n- db.old=o\n"},
		{"array elements by position",
			`{"hosts":["a","b","c"]}`,
			`{"hosts":["a","x"]}`,
			"  hosts[0]=a\n~ hosts[1]=b->x\n- hosts[2]=c\n"},
		{"an empty base: everything is new",
			``, `{"a":"1","b":{"c":"2"}}`,
			"+ a=1\n+ b.c=2\n"},
		{"a key with a dot is not a nested key",
			`{"client.orders":"1"}`,
			`{"client":{"orders":"1"}}`,
			"- client.orders=1\n+ client.orders=1\n"},
		{"the very first field removed",
			`{"gone":"g","a":"1"}`,
			`{"a":"1"}`,
			"- gone=g\n  a=1\n"},
	} {
		var base []Field
		if tc.base != "" {
			base = doc(t, tc.base)
		}
		got := marked(Diff(base, doc(t, tc.branch)))
		if got != tc.want {
			t.Errorf("%s:\n%s\nwant\n%s", tc.name, got, tc.want)
		}
	}
}

// Removed fields keep their own path, for the tree view.
func TestDiffKeepsPaths(t *testing.T) {
	fields, marks := Diff(doc(t, `{"db":{"old":"o"}}`), nil)
	if len(fields) != 1 || marks[0].Change != Removed || len(fields[0].Path) != 2 || fields[0].Path[0].Key != "db" {
		t.Errorf("fields = %+v, marks %v", fields, marks)
	}
}
