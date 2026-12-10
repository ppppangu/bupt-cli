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
Wait+Screen /接入代码/
Sleep 400ms
Right
Wait+Screen /qwen-demo/
Wait+Screen /64K/
Sleep 1.3s
Right
Wait+Screen /开始多轮流式对话/
Sleep 700ms
Enter
Wait+Screen /对话 · qwen-demo/
Sleep 600ms
Escape
Wait+Screen /浏览态/
Type "k"
Wait+Screen /课程调试/
Sleep 500ms
Enter
Wait+Screen /课程调试/
Sleep 400ms
Type "i"
Wait+Screen /输入态/
Type "GPU 和 CPU 有什么区别？"
Sleep 400ms
Enter
Wait+Screen /并行处理/
Wait+Screen /34 Token/
Sleep 4.5s
Hide
Escape
Type "q"
