package desktop

import "testing"

func TestShort(t *testing.T) {
	for in, want := range map[string]string{
		`会在 C:\Users\someone\Downloads\测试模型文件夹 里写文件：a_弹窗测试.txt`:             `会在 …\Downloads\测试模型文件夹 里写文件：a_弹窗测试.txt`,
		`会删除文件：D:/one/two/three/four/five/six.blend`:                        `会删除文件：…/five/six.blend`,
		`it writes files in C:\Users\someone\Downloads\house: a.txt, b.txt`: `it writes files in …\Downloads\house: a.txt, b.txt`,
		`会在 D:\模型\输出 里写文件：a.txt`:                                            `会在 D:\模型\输出 里写文件：a.txt`,
		`会联网访问 example.com`:                                                 `会联网访问 example.com`,
	} {
		if got := short(in); got != want {
			t.Errorf("%s:\n got %s\nwant %s", in, got, want)
		}
	}
}
