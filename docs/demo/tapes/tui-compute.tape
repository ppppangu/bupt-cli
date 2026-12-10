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
Wait+Screen /大模型 API/
Wait+Screen /算力服务器/
Sleep 700ms
Type "2"
Wait+Screen /我的服务器/
Wait+Screen /course-dev/
Sleep 900ms
Right
Wait+Screen /普惠1号资源池/
Wait+Screen /ARM资源池/
Sleep 1.3s
Right
Wait+Screen /gpu-a/
Sleep 800ms
Enter
Wait+Screen /用此机型新建服务器/
Sleep 700ms
Enter
Wait+Screen /服务器名称/
Wait+Screen /1.25 积分/
Sleep 900ms
Type "/"
Ctrl+U
Type "服务器名称"
Enter
Sleep 150ms
Enter
Type "lab"
Enter
Sleep 400ms
Type "/"
Ctrl+U
Type "新建服务器"
Enter
Sleep 150ms
Enter
Wait+Screen /确认新建服务器/
Wait+Screen /A100-40GB/
Wait+Screen /1.25 积分/
Wait+Screen /提交创建请求/
Sleep 2.0s
Enter
Wait+Screen /连接 SSH/
Sleep 1.5s
Type "/"
Ctrl+U
Type "连接 SSH"
Enter
Sleep 150ms
Enter
Wait+Screen /student@gpu-lab/
Sleep 700ms
Type "hostname"
Enter
Wait+Screen /student@gpu-lab.*hostname/
Sleep 1.1s
Type "exit"
Enter
Wait+Screen /本页筛选.*连接 SSH/
Escape
Wait+Screen /仅停机（继续计费）/
Sleep 500ms
Type "/"
Ctrl+U
Type "仅停机（继续计费）"
Enter
Sleep 150ms
Enter
Wait+Screen /确认仅停机（继续计费）/
Sleep 1.2s
Enter
Wait+Screen /已停机/
Escape
Sleep 2.5s
Hide
Type "q"
