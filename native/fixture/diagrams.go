package fixture

// Diagram is a Mermaid diagram of the samples, to look at how diagrams are
// drawn: a source, as a reply holds it between mermaid fences.
type Diagram struct {
	Name, Source string
}

// Diagrams are one diagram of each of the kinds a reply most often holds, in
// Chinese where the labels are, and one with a mistake in it (broken).
var Diagrams = []Diagram{
	{"flowchart", `flowchart TD
    A[客户端] -->|Connect RPC| B(hub)
    B --> C{节点在线?}
    C -->|是| D[反向代理到节点]
    C -->|否| E[返回 Unavailable]
    D --> F[(SQLite)]
    subgraph node [节点]
      D
      F
      G[[智能体进程]]
    end
    D -.-> G
    G ==> H>输出事件]`},
	{"sequence", `sequenceDiagram
    autonumber
    participant U as 用户
    participant H as Hub
    participant N as Node
    U->>H: SendMessage
    activate H
    H->>N: 转发
    alt 节点在线
        N-->>H: 事件流
    else 节点离线
        H-->>U: Unavailable
    end
    loop 每个事件
        H-->>U: Watch 推送
    end
    Note over U,N: 回放窗口按 boot/seq 续传
    deactivate H`},
	{"class", `classDiagram
    class Driver {
      <<interface>>
      +Agent() string
      +Probe(ctx) Caps
      +Start(spec) Session
    }
    class Claude
    class Codex
    Driver <|.. Claude
    Driver <|.. Codex
    Session "1" *-- "many" Item : timeline
    class Session {
      -rev uint64
      +Do(fn)
    }`},
	{"state", `stateDiagram-v2
    [*] --> Idle
    Idle --> Running: send
    state Running {
      [*] --> Thinking
      Thinking --> Tool: call
      Tool --> Thinking: result
    }
    Running --> Waiting: approval
    Waiting --> Running: approve
    Running --> Idle: done
    Running --> [*]: crash`},
	{"er", `erDiagram
    SESSION ||--o{ ITEM : has
    SESSION {
        string id PK
        int rev
    }
    ITEM {
        string id PK
        string session_id FK
        blob body
    }
    ITEM ||--o| ITEM_DETAIL : "full output"`},
	{"gantt", `gantt
    title 原生界面迁移
    dateFormat YYYY-MM-DD
    section 基础
    骨架           :done, a1, 2026-11-20, 5d
    同步层         :done, a2, after a1, 6d
    section IDE
    编辑器         :active, b1, 2026-12-01, 7d
    小地图         :b2, after b1, 3d
    section 发版
    真机验证       :crit, c1, 2026-12-15, 4d`},
	{"pie", `pie title 节点上的会话
    "Claude" : 42
    "Codex" : 25
    "Antigravity" : 18
    "OpenCode" : 9`},
	{"gitgraph", `gitGraph
    commit
    branch feat
    checkout feat
    commit
    commit
    checkout main
    commit
    merge feat
    commit`},
	{"mindmap", `mindmap
  root((Trizano))
    hub
      授权
      事件聚合
    node
      驱动
        claude
        codex
      终端
    客户端
      Web
      安卓
      桌面`},
	{"journey", `journey
    title 配对新设备
    section 浏览器
      打开页面: 5: 用户
      输入配对码: 3: 用户
    section Hub
      批准: 4: 管理员
      签发票据: 5: Hub`},
	{"timeline", `timeline
    title 版本
    v0.10.0 : 改名 Trizano
    v0.12.0 : 讨论室 : IDE Markdown
    v0.13.0 : 原生界面`},
	{"flowchart-lr", `flowchart LR
    a((开始)) --> b[/输入/] --> c[\处理\] --> d{{判断}} --> e[(库)]
    d --> f>标记] --> g([结束])
    classDef hot fill:#f96,stroke:#333,stroke-width:2px
    class d hot`},
	{"broken", `flowchart TD
    A[开始] --> B{检查}
    B -->|是| C
    B --`},
}
