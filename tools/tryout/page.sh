set -x; mkdir -p $SHOTS /tmp/w; cp -r web /tmp/w/a; cp -r web /tmp/w/b
sed -i '' 's/background-attachment: fixed;//' /tmp/w/b/style.css
echo '<h1 style="color:red">hello 你好</h1><p>text</p>' > /tmp/w/plain.html
(cd /tmp/w && python3 -m http.server 8124 >/dev/null 2>&1 &)
sleep 2; i=0
for u in http://127.0.0.1:8124/plain.html https://example.com http://127.0.0.1:8124/a/index.html http://127.0.0.1:8124/b/index.html; do
  i=$((i+1)); (open $u &) ; sleep 12; screencapture -x $SHOTS/page-$i.png
done
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to true'
sleep 3; screencapture -x $SHOTS/page-dark.png
SHOTS=/tmp/shots/dark2 go test -v -count=1 -timeout 5m -run TestPrompt ./internal/desktop
