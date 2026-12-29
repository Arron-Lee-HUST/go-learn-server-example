import { defineConfig } from "vitepress"

export default defineConfig({
  title: "Go 从 0 到 100",
  description: "从 Go 语言零基础到生产级后端工程：系统教程、可运行 Demo、项目实战与阶段验收。",
  base: "/go-learn-server-example/",
  cleanUrls: true,
  themeConfig: {
    nav: [
      { text: "学习路线", link: "/roadmap" },
      { text: "动手实验", link: "/practice/labs" },
      { text: "项目实战", link: "/projects/task-cli" },
      { text: "开始学习", link: "/beginner/01-environment" }
    ],
    sidebar: [
      { text: "学习导航", items: [{ text: "路线总览", link: "/roadmap" }, { text: "学习方法与验收", link: "/study-guide" }] },
      { text: "阶段一：Go 入门", items: [{ text: "环境与第一个程序", link: "/beginner/01-environment" }, { text: "变量、类型与流程控制", link: "/beginner/02-types-control" }, { text: "函数与包", link: "/beginner/03-functions-packages" }] },
      { text: "阶段二：核心语法", items: [{ text: "数组、切片与 Map", link: "/syntax/collections" }, { text: "指针、结构体与方法", link: "/syntax/struct-methods" }, { text: "接口与组合", link: "/syntax/interfaces" }] },
      { text: "阶段三：进阶特性", items: [{ text: "错误处理与 defer", link: "/advanced/errors" }, { text: "泛型、反射与 Context", link: "/advanced/generics-context" }] },
      { text: "阶段四：并发编程", items: [{ text: "Goroutine 与 Channel", link: "/concurrency/goroutine-channel" }, { text: "同步原语与并发安全", link: "/concurrency/synchronization" }] },
      { text: "阶段五：标准库与工程", items: [{ text: "标准库实践", link: "/standard-library/core" }, { text: "测试与工程质量", link: "/standard-library/testing" }] },
      { text: "阶段六：网络编程", items: [{ text: "HTTP 服务与客户端", link: "/network/http" }, { text: "TCP、WebSocket 与 RPC", link: "/network/protocols" }] },
      { text: "阶段七：Go 后端开发", items: [{ text: "REST API 分层设计", link: "/backend/rest-api" }, { text: "数据库、缓存与认证", link: "/backend/data-auth" }] },
      { text: "阶段八：高级架构", items: [{ text: "架构模式与微服务", link: "/architecture/microservices" }, { text: "消息、事务与容错", link: "/architecture/resilience" }] },
      { text: "阶段九：底层原理与性能", items: [{ text: "GMP、GC 与内存", link: "/internals/runtime" }, { text: "性能分析与优化", link: "/internals/profiling" }] },
      { text: "阶段十：综合项目", items: [{ text: "项目实战路线", link: "/projects/capstone" }, { text: "用户 API 连续实验", link: "/projects/user-api-workshop" }, { text: "任务管理 CLI", link: "/projects/task-cli" }, { text: "Gin + MySQL 用户 API", link: "https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/13-user-api" }] },
      { text: "练习与参考", items: [{ text: "动手实验室", link: "/practice/labs" }, { text: "Go 工具链速查", link: "/reference/commands" }] }
    ],
    search: { provider: "local" },
    socialLinks: [{ icon: "github", link: "https://github.com/Arron-Lee-HUST/go-learn-server-example" }],
    footer: { message: "Learn deeply. Build confidently. Ship responsibly.", copyright: "Go 从 0 到 100 · 持续迭代" }
  }
})
