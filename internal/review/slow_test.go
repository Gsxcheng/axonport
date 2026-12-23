package review

import (
	"strings"
	"testing"
	"time"
)

// Nothing that fits into a call may keep the rules busy for long.
func TestSlow(t *testing.T) {
	for _, p := range []string{"open(", "os.remove(", "a = ", "f'{a}' ", "f'{", "x.save();", "a=b;", "P = 'a'\n", "a + ", "'a' + ", "os.path.join(", "[", "lambda ", "bpy.ops.render.render(", "img.filepath = 'D:/work/a.png'\n", "(a,", "\"\"\"", "1", "\\\n", "#", "x.save(\n", "f'{a:{a}}'", "open('a' + ", "for i in range(3): ", "for i in l: ", "l = [1]\n", "l=[1];len(l);", "getattr(", "f(1,"} {
		at := time.Now()
		Python(strings.Repeat(p, (256<<10)/len(p)), Disk{})
		if d := time.Since(at); d > 10*time.Second {
			t.Errorf("%q takes %v", p, d)
		}
	}
}
