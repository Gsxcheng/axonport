package main

// The terminal's way to the part of the program that works for another
// computer, for a computer without a screen, such as a Linux server. It asks
// the program that runs, with the key that only this user can read.

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hub.local/internal/desktop"
	"hub.local/internal/hub"
	"hub.local/internal/pair"
)

const helperUsage = `Usage: axonport helper <command>

  status            how it stands: on or off, the folder, the computers, the jobs
  on [folder]       let another computer use this one, in this folder
  off               no longer; jobs that run are stopped
  code              show a code for pairing, for 5 minutes
  yes | no          answer a computer that waits to be paired
  stop [job]        stop every job, or one
  forget <id>       cut off a computer; it has to be paired again
  pair <address> <code> <folder>   use another computer from this one; files go from and to the folder

The program itself has to run, for instance as "axonport --headless".`

func helperCommand(args []string) error {
	fs := flag.NewFlagSet("helper", flag.ContinueOnError)
	dataDir := fs.String("data", env("DATA", defaultData()), "folder for settings, tokens and logs")
	adminAddr := fs.String("admin-listen", env("ADMIN_LISTEN", "127.0.0.1:9191"), "address of the management page")
	fs.Usage = func() { fmt.Fprintln(os.Stderr, helperUsage) }
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		return errors.New("no command")
	}
	key, err := os.ReadFile(filepath.Join(*dataDir, "window.key"))
	if err != nil {
		return errors.New("the program does not run, or runs for another user: start it first, for instance with --headless")
	}
	call := func(method, path string, body any, out any) error {
		var r io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, "http://"+*adminAddr+path, r)
		req.Header.Set("X-Key", string(key))
		req.Header.Set("Content-Type", "application/json")
		c := &http.Client{Timeout: 4 * time.Minute, Transport: &http.Transport{Proxy: nil}}
		resp, err := c.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			var e struct {
				Error string            `json:"error"`
				Say   map[string]string `json:"say"`
			}
			json.Unmarshal(b, &e)
			if t := e.Say[lang()]; t != "" {
				return errors.New(t)
			}
			if e.Error != "" {
				return errors.New(e.Error)
			}
			return errors.New(resp.Status)
		}
		if out != nil {
			return json.Unmarshal(b, out)
		}
		return nil
	}
	zh := lang() == "zh"
	pick := func(a, b string) string {
		if zh {
			return a
		}
		return b
	}
	switch rest[0] {
	case "status":
		var v hub.PairView
		if err := call("GET", "/api/pair", nil, &v); err != nil {
			return err
		}
		printStatus(v, pick)
	case "on":
		folder := ""
		if len(rest) > 1 {
			folder, _ = filepath.Abs(rest[1])
		}
		if err := call("POST", "/api/pair/helper", map[string]any{"on": true, "path": folder}, nil); err != nil {
			return err
		}
		fmt.Println(pick("已打开。下一步：axonport helper code", "On. Next: axonport helper code"))
	case "off":
		if err := call("POST", "/api/pair/helper", map[string]any{"on": false}, nil); err != nil {
			return err
		}
		fmt.Println(pick("已关闭，别的电脑连不上这台了。", "Off: no other computer can connect now."))
	case "code":
		var w pair.Window
		if err := call("POST", "/api/pair/code", map[string]any{"on": true}, &w); err != nil {
			return err
		}
		var v hub.PairView
		call("GET", "/api/pair", nil, &v)
		fmt.Printf(pick("配对码：%s %s（5 分钟内有效，用一次就作废）\n", "Code: %s %s (good for 5 minutes, once)\n"), w.Code[:3], w.Code[3:])
		if len(v.Addresses) > 0 {
			fmt.Println(pick("在主电脑上填这台的地址：", "On the main computer, enter this address:"), strings.Join(v.Addresses, pick(" 或 ", " or ")))
		}
		fmt.Println(pick("对方输码以后，运行 axonport helper yes 允许。", "When it has entered the code, run axonport helper yes to allow it."))
	case "yes", "no":
		var v hub.PairView
		if err := call("GET", "/api/pair", nil, &v); err != nil {
			return err
		}
		if v.Code == nil || v.Code.Asking == nil {
			return errors.New(pick("现在没有电脑在等回答。", "No computer waits for an answer now."))
		}
		a := v.Code.Asking
		if err := call("POST", "/api/pair/answer", map[string]any{"id": a.ID, "answer": rest[0]}, nil); err != nil {
			return err
		}
		if rest[0] == "yes" {
			fmt.Printf(pick("已允许「%s」（%s）。它只能在 %s 里干活。\n", "Allowed %s (%s). It can only work in %s.\n"), a.Name, a.From, v.Folder)
		} else {
			fmt.Println(pick("已拒绝。", "Refused."))
		}
	case "stop":
		id := ""
		if len(rest) > 1 {
			id = rest[1]
		}
		var n struct{ Stopped int }
		if err := call("POST", "/api/pair/stop", map[string]any{"id": id}, &n); err != nil {
			return err
		}
		fmt.Println(pick("已停下。", "Stopped."))
	case "forget":
		if len(rest) < 2 {
			return errors.New("forget <id>; the ids are in: axonport helper status")
		}
		if err := call("POST", "/api/pair/forget", map[string]any{"id": rest[1]}, nil); err != nil {
			return err
		}
		fmt.Println(pick("已断开，两边都忘掉了对方。", "Cut off: both have forgotten each other."))
	case "pair":
		if len(rest) < 4 {
			return errors.New("pair <address> <code> <folder>")
		}
		folder, _ := filepath.Abs(rest[3])
		fmt.Println(pick("在等那台电脑上点「允许」……", "Waiting for Allow on the other computer…"))
		var out struct{ ID string }
		if err := call("POST", "/api/pair/with", map[string]any{"url": rest[1], "text": rest[2], "path": folder}, &out); err != nil {
			return err
		}
		fmt.Println(pick("连上了，插件是 ", "Paired; the plugin is ") + out.ID)
	default:
		fs.Usage()
		return fmt.Errorf("unknown command %q", rest[0])
	}
	return nil
}

func lang() string {
	if desktop.Chinese() {
		return "zh"
	}
	return "en"
}

func printStatus(v hub.PairView, pick func(string, string) string) {
	state := pick("关着", "off")
	if v.Serving {
		state = pick("开着", "on")
	}
	fmt.Printf(pick("这台：%s（%s）  让别的电脑来用：%s\n", "This computer: %s (%s)  used by others: %s\n"), v.Name, v.System, state)
	if !v.Can {
		fmt.Println(pick("这台没法把活关在文件夹里：", "Jobs cannot be held in a folder here: ") + v.CantWhy)
	}
	if v.Problem != "" {
		fmt.Println(pick("问题：", "Problem: ") + v.Problem)
	}
	if v.Folder != "" {
		fmt.Println(pick("干活的文件夹：", "Work folder: ") + v.Folder)
	}
	if len(v.Addresses) > 0 {
		fmt.Println(pick("地址：", "Address: ") + strings.Join(v.Addresses, ", "))
	}
	for _, m := range v.Mains {
		fmt.Printf(pick("  用这台的电脑：%s  [%s]\n", "  used by: %s  [%s]\n"), m.Name, m.ID)
	}
	for _, p := range v.Helpers {
		fmt.Printf(pick("  这台在用的电脑：%s %s  [%s]\n", "  uses: %s %s  [%s]\n"), p.Name, p.Addr, p.ID)
	}
	for _, j := range v.Jobs {
		fmt.Printf("  %s  %-8s %s\n", j.ID, j.State, oneLine(j.Command))
	}
	if v.Code != nil {
		fmt.Printf(pick("配对码：%s，", "Code: %s, "), v.Code.Code)
		if v.Code.Asking != nil {
			fmt.Printf(pick("「%s」在等你回答：axonport helper yes 或 no\n", "%s waits: axonport helper yes or no\n"), v.Code.Asking.Name)
		} else {
			fmt.Println(pick("还没有电脑来配对", "no computer has come yet"))
		}
	}
}

func oneLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len([]rune(s)) > 70 {
		s = string([]rune(s)[:70]) + "…"
	}
	return s
}

// pairQuestion is the window that asks before another computer may use this one.
func pairQuestion(a pair.Asking, folder string, chinese bool) desktop.Question {
	pick := func(zh, en string) string {
		if chinese {
			return zh
		}
		return en
	}
	sys := map[string]string{"windows": "Windows", "macos": "macOS", "linux": "Linux"}[a.System]
	q := desktop.Question{Title: pick("AxonPort：让另一台电脑来用这台吗？", "AxonPort: let another computer use this one?"),
		Head: a.Name + " · " + a.From, Until: time.Now().Add(2 * time.Minute).UnixMilli(),
		Deny: pick("不允许", "Refuse"), Once: pick("允许", "Allow"),
		Countdown: pick("还剩 %d 秒，不回答就当不允许", "%d s left; no answer means no"),
		Name:      a.Name, Wants: pick("你的另一台电脑想用这台电脑干活：", "Your other computer wants to work on this one:"),
		Level: 1, LevelText: pick("留意", "Take a look"), LevelNote: pick("配对码对上了，确认是你自己的电脑再点", "The code was right; make sure it is your own computer"),
		Do: []string{pick("在这个文件夹里跑命令、渲染："+folder, "run commands and renders in this folder: "+folder),
			pick("把文件送进这个文件夹，再拿回去", "put files into that folder and take them back")},
		Facts: [][2]string{{pick("从哪里", "From"), a.From + "  " + sys}, {pick("文件夹外", "Outside"), pick("系统挡住，改不了别的文件", "held off by the system: it cannot change other files")},
			{pick("断开", "Cut off"), pick("页面上点「断开」，或托盘里「全部停下」", "press Cut off on the page, or Stop everything in the tray")}},
		Hint:     pick("允许以后它一直能用，直到你点「断开」。不认识这台电脑就点「不允许」。", "Once allowed, it can work here until you cut it off. If you do not know this computer, refuse."),
		Unproved: pick("名字是那台电脑自己报的", "The name is the one that computer gives itself"),
		Body:     pick("电脑名：", "Computer: ") + a.Name + "\n" + pick("地址：", "Address: ") + a.From + "\n" + pick("系统：", "System: ") + sys + "\n" + pick("文件夹：", "Folder: ") + folder,
		Details:  pick("看完整内容", "See everything")}
	return q
}

// working is the tray's line while this computer works for another one.
func working(who []string, jobs int, chinese bool) string {
	name := strings.Join(who, ", ")
	if chinese {
		if name == "" {
			return fmt.Sprintf("正在为另一台电脑干活：%d 个在跑", jobs)
		}
		return fmt.Sprintf("正在为「%s」干活：%d 个在跑", name, jobs)
	}
	if name == "" {
		return fmt.Sprintf("Working for another computer: %d running", jobs)
	}
	return fmt.Sprintf("Working for %s: %d running", name, jobs)
}
