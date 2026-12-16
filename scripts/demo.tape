# Renders docs/assets/demo.gif. Needs vhs (https://github.com/charmbracelet/vhs)
# and git-incognito on PATH. Run from the repo root: vhs scripts/demo.tape
Output docs/assets/demo.gif
Set Shell "bash"
Set FontSize 18
Set Width 1200
Set Height 520
Set Padding 20
Set TypingSpeed 40ms

Type "git incognito demo"
Enter
Sleep 4s
Type "git incognito demo --json | head -c 160"
Enter
Sleep 3s
