Require bupt
Set Shell bash
Set Columns 108
Set Rows 30
Set FontSize 16
Set FontFamily "Noto Sans Mono CJK SC, Menlo, monospace"
Set Padding 14
Set Framerate 10
Set TypingSpeed 14ms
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
Wait+Screen /课程调试/
Sleep 600ms
Screenshot workbench.png
Sleep 500ms

# 2. Key creation modal (Space check + Enter confirm)
Type "n"
Wait+Screen /创建调用密钥/
Wait+Screen /qwen-demo/
Enter
Type "homework"
Enter
Sleep 300ms
Space
Sleep 350ms
Screenshot key-scope.png
Sleep 500ms
Escape
Sleep 350ms
Wait+Screen /课程调试/

# 3. Model catalog
Right
Sleep 250ms
Right
Wait+Screen /qwen-demo/
Wait+Screen /64K/
Sleep 400ms
Screenshot model-catalog.png
Sleep 500ms

# 4. Streaming multi-turn chat reply
Right
Wait+Screen /开始多轮流式对话/
Enter
Wait+Screen /对话 · qwen-demo/
Escape
Wait+Screen /浏览态/
Type "k"
Wait+Screen /课程调试/
Enter
Wait+Screen /课程调试/
Type "i"
Wait+Screen /输入态/
Type "GPU 和 CPU 有什么区别？"
Enter
Wait+Screen /并行处理/
Wait+Screen /34 Token/
Sleep 600ms
Screenshot model-reply.png
Sleep 500ms
Escape
Sleep 300ms
Escape
Sleep 300ms
Wait+Screen /开始多轮流式对话/

# 5. School live compute pools detail
Type "2"
Wait+Screen /我的服务器/
Right
Wait+Screen /普惠1号资源池/
Enter
Wait+Screen /宿主机/
Wait+Screen /排队队列/
Sleep 500ms
Screenshot compute-pools.png
Sleep 500ms
Escape
Sleep 300ms
Wait+Screen /ARM资源池/

# 6. GPU create confirmation screen (price + spec + deadline)
Right
Wait+Screen /gpu-a/
Enter
Wait+Screen /用此机型新建服务器/
Enter
Wait+Screen /服务器名称/
Wait+Screen /1.25 积分/
Type "/"
Ctrl+U
Type "服务器名称"
Enter
Sleep 150ms
Enter
Type "lab"
Enter
Sleep 300ms
Type "/"
Ctrl+U
Type "新建服务器"
Enter
Sleep 150ms
Enter
Wait+Screen /确认新建服务器/
Wait+Screen /A100-40GB/
Wait+Screen /提交创建请求/
Sleep 500ms
Screenshot gpu-quote.png
Sleep 500ms

# 7. Billing overview (dual points + 7-day summary)
Type "4"
Wait+Screen /模型积分余额/
Wait+Screen /算力积分余额/
Sleep 600ms
Screenshot billing-overview.png
Sleep 500ms

Hide
Type "q"
Sleep 200ms
Type "q"
