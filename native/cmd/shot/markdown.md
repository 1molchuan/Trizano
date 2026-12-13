Markdown 示例一：文字、链接与列表。

# 一级标题

## 二级标题

### 三级标题

#### 四级标题

##### 五级标题

正文带 **加粗**、*斜体*、~~删除线~~、`行内代码`、[外部链接](https://example.com)，和自动链接 https://github.com/1molchuan/Trizano 。

行内代码里的文件 `native/app/markdown/links.go:42`、网址 `localhost:5733` 和 `github.com/1molchuan/Trizano`，路由 `/api/v1/users` 和媒体类型 `application/json` 不是链接。

文件链接 [links.go](native/app/markdown/links.go#L12) 和 [hosts](file:///etc/hosts)。

- 无序列表
- 第二项
  - 嵌套一层
    - 再嵌套一层

1. 有序列表
2. 第二项
   1. 嵌套的有序

- [x] 已完成的待办
- [ ] 未完成的待办

> 引用：好的代码像好的文章，读起来不费力。

> [!NOTE]
> 提示块

<!-- part -->

Markdown 示例二：分隔线、表格与代码。

---

| 名称 | 说明 | 数值 |
|---|---|---:|
| hub | 入口 | 1 |
| node | 节点 | 23 |

| 第一列 | 第二列 | 第三列 | 第四列 | 第五列 | 第六列 | 第七列 | 第八列 |
|---|---|---|---|---|---|---|---|
| 宽表要能横向滚动 | 每一格都有一些文字 | 好让它超出栏宽 | 看看怎么显示 | 第五格 | 第六格 | 第七格 | 第八格 |

```go
func main() {
	fmt.Println("hello")
}
```

```bash
go test ./...
```

```
make dev
```

```console
$ git status
```

<!-- part -->

Markdown 示例三：公式、图表、图片与 HTML。

行内公式 $E = mc^2$，和独立公式：

$$
\int_0^1 x^2 \, dx = \frac{1}{3}
$$

```mermaid
graph TD
  A[开始] --> B{判断}
  B -->|是| C[结束]
  B -->|否| A
```

![示例图片](data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAKAAAABgCAIAAAAVRe7OAAAA8ElEQVR4nOzRUQkAIBBEwRMujJlMbCwxw/0tszy2wPQ+d1Uptf5nuQMMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABAwYMGDBgwIABT4HfAOzNA8kgPuKmAAAAAElFTkSuQmCC)

HTML：<b>粗体标签</b>、<kbd>Ctrl</kbd> 和 <span>span</span>。

<div>块级 HTML</div>

脚注[^1]。

[^1]: 脚注的内容。
