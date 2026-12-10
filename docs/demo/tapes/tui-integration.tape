Require bupt
Set Shell bash
Set Columns 104
Set Rows 30
Set FontSize 16
Set FontFamily "Noto Sans Mono CJK SC, Menlo, monospace"
Set Padding 14
Set Framerate 12
Set TypingSpeed 18ms
Set CursorBlink false
Set Theme { "background": "#111923", "foreground": "#e6edf3", "cursor": "#76b7ff" }

Hide
Type 'test "$BUPT_DEMO_FIXTURE" = 1 || exit 2; PS1="❯ "; clear'
Enter
Sleep 300ms
Show
Type "bupt tui"
Enter
Wait+Screen /API 密钥/
Sleep 700ms
Right
Wait+Screen /Base URL/
Wait+Screen /示例格式/
Sleep 800ms
Type "/"
Ctrl+U
Type "调用密钥"
Enter
Sleep 150ms
Enter
Wait+Screen /程序开发/
Sleep 500ms
Type "/"
Ctrl+U
Type "程序开发"
Sleep 150ms
Enter
Wait+Screen /export BUPT_API_KEY/
Sleep 900ms
Escape
Type "/"
Ctrl+U
Type "示例格式"
Enter
Sleep 150ms
Enter
Wait+Screen /Python 标准库/
Type "/"
Ctrl+U
Type "Python"
Sleep 150ms
Enter
Wait+Screen /import os/
Sleep 1.5s
Hide
Type "s"
Wait+Screen /保存到新文件/
Type "example.py"
Enter
Wait+Screen /已保存/
Show
Enter
Wait+Screen /选择示例格式/
Type "/"
Ctrl+U
Type "curl"
Sleep 150ms
Enter
Wait+Screen /curl /
Escape
Sleep 1.2s
Type "c"
Wait+Screen /已向终端发送复制请求/
Sleep 2.2s
Hide
Type "s"
Wait+Screen /保存到新文件/
Type "example.sh"
Enter
Wait+Screen /已保存/
Type "q"
