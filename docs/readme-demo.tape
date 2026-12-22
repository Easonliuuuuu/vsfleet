# Regenerate from the repository root: vhs docs/readme-demo.tape
Output docs/assets/vsfleet.gif

Require go

Set Shell "bash"
Set FontSize 16
Set FontFamily "DejaVu Sans Mono, monospace"
Set Width 1200
Set Height 760
Set Padding 20
Set Theme { "name": "vsfleet", "black": "#16161e", "red": "#ff7b72", "green": "#7ee787", "yellow": "#e3b341", "blue": "#7aa2f7", "magenta": "#bb9af7", "cyan": "#7dcfff", "white": "#e4e4e4", "brightBlack": "#565f89", "brightRed": "#ff7b72", "brightGreen": "#7ee787", "brightYellow": "#e3b341", "brightBlue": "#7aa2f7", "brightMagenta": "#bb9af7", "brightCyan": "#7dcfff", "brightWhite": "#ffffff", "background": "#16161e", "foreground": "#e4e4e4", "selectionBackground": "#3b4a6b", "cursorAccent": "#16161e" }
Set TypingSpeed 35ms
Set Framerate 24
Set PlaybackSpeed 1

Env TERM "xterm-256color"
Env COLORTERM "truecolor"
Env NO_COLOR ""

Env CI ""
Env VSFLEET_NO_WELCOME ""
Env VSFLEET_NO_UPDATE_NOTIFIER "1"

# Build outside the recording; all visible inventory comes from the offline demo.
Hide
Type "demo_dir=$(mktemp -d /tmp/vsfleet-readme-demo.XXXXXX)"
Enter
Type `go build -o "$demo_dir/vsfleet" ./cmd/vsfleet && echo VSFLEET_''DEMO_READY`
Enter
Wait+Screen@5m /VSFLEET_DEMO_READY/
Type `export PATH="$demo_dir:$PATH"; export PS1='$ '`
Enter
Type "clear"
Enter
Show
Sleep 600ms
Type@100ms "vsfleet demo"
Sleep 600ms
Enter
# No keys until the complete 2.8-second welcome animation has finished.
Wait+Screen /api-01/
Sleep 1800ms

# Start on what needs attention, then open the first alarm's objects.
Type "0"
Wait+Screen /LAST 24 HOURS/
Sleep 3200ms
Screenshot docs/assets/vsfleet.png
Sleep 400ms
Enter
Wait+Screen /5 Datastores/
Sleep 2000ms
Escape
Wait+Screen /LAST 24 HOURS/
Sleep 600ms

# Chart the whole vCenter, then widen the range.
Tab
Wait+Screen /Highest/
Sleep 1800ms
Type ">"
Wait+Screen /24h/
Sleep 1800ms

# Stored captures: growth with fill dates, then what changed.
Type "H"
Wait+Screen /FULL BY/
Sleep 3000ms
Escape
Wait+Screen /Highest/
Sleep 400ms
Type "D"
Wait+Screen /baseline/
Sleep 1200ms
Down 3
Sleep 1800ms
Escape
Wait+Screen /Highest/
Sleep 400ms

# Compare clusters side by side.
Type "4"
Wait+Screen /compute-b/
Sleep 2600ms

# Inspect a VM, its CPU charts, then its changes and vCenter events together.
Type "1"
Wait+Screen /ad-dc-01/
Sleep 500ms
Type "/"
Type@110ms "wiki-05"
Enter
Sleep 500ms
Enter
Wait+Screen /CPU usage/
Sleep 2400ms
Type "1"
Wait+Screen /Sizing signal/
Sleep 1800ms
Type "h"
Wait+Screen /stored assessments/
Sleep 900ms
Type "3"
Wait+Screen /snapshot created/
Sleep 2400ms
Escape
Sleep 400ms
Escape
Sleep 400ms
Escape
Sleep 400ms

# Trace a distributed switch down to its physical uplinks.
Type "6"
Wait+Screen /DVS-Production/
Sleep 1300ms
Enter
Wait+Screen /distributed switch/
Sleep 900ms
Type "1"
Wait+Screen /PHYSICAL/
Sleep 2600ms
Escape
Sleep 400ms

# Connect the second vCenter, then search the estate while the third is down.
Type "c"
Wait+Screen /Contexts/
Sleep 1000ms
Down
Enter
Wait+Screen /edge-vc  ·  2 connected/
Type "1"
Wait+Screen /10.42.0.211/
Sleep 800ms
Type "a"
Wait+Screen /all 3 vCenters/
Sleep 1000ms
Type "/"
Type@140ms "api-01"
Sleep 1000ms
Tab
Wait+Screen /not searched/
Sleep 3500ms
Hide
Escape
Sleep 300ms
Escape
Sleep 300ms
Type "q"
Sleep 500ms
Type `rm -rf -- "$demo_dir"`
Enter
