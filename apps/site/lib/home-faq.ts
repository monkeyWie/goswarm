import type { Locale } from "./i18n";

type Entry = {
  en: [question: string, answer: string];
  "zh-CN": [question: string, answer: string];
};

const questions: Entry[] = [
  {
    "zh-CN": [
      "已经在用 Codex 或 Claude Code，为什么还需要 Goswarm？",
      "Goswarm 把不同 Agent 的会话放在同一个项目下。你可以让 Codex 先出方案，再把实现交给 Claude Code，在原会话里看结果。只用一个 Agent 也可以直接开工。",
    ],
    en: [
      "I already use Codex or Claude Code. What does Goswarm add?",
      "Goswarm keeps conversations with different agents together by project. You can ask Codex for a plan, hand it to Claude Code and review the result in the original chat. You can also work with just one agent.",
    ],
  },
  {
    "zh-CN": [
      "能继续用我现有的模型订阅吗？",
      "可以。在运行 Agent 的电脑上登录对应工具，Goswarm 会沿用它的账号或 API 配置。模型订阅和 API 用量由对应的服务商计费。",
    ],
    en: [
      "Can I keep my existing model subscriptions?",
      "Yes. Sign in to each agent on the computer where it runs. Goswarm uses that agent’s account or API settings. Your provider bills you for subscriptions and API usage.",
    ],
  },
  {
    "zh-CN": [
      "Agent 协同需要多台电脑吗？",
      "一台就够。你可以在一个工作台里给多个 Agent 分配任务、查看进度。它们可以在一台电脑上协作，也可以分别在不同的电脑上运行。",
    ],
    en: [
      "Do I need multiple computers for Agent Swarm?",
      "One computer is enough. You can assign tasks and track progress in one workspace, whether your agents run on one computer or several.",
    ],
  },
  {
    "zh-CN": [
      "使用设备互联，每台电脑都要安装 Agent 吗？",
      "不用。比如 Agent 在 Mac 上运行，Windows 和 Linux 测试机只需运行 Goswarm、备好测试工具并授权这台 Mac。Agent 就能把对应版本发到两台电脑上，运行测试并汇报结果。你可以随时在任一测试机上撤销授权。",
    ],
    en: [
      "Does Device Link need an agent on every computer?",
      "No. If your agent runs on a Mac, run Goswarm on the Windows and Linux machines, set up the test tools and authorize your Mac. The agent can send each build to the right machine, run the tests and report the results. You can revoke access on either machine at any time.",
    ],
  },
  {
    "zh-CN": [
      "能在 Windows 电脑上接着处理 Mac 的任务吗？",
      "可以。在 Mac 上打开远程访问，在 Windows 电脑的设备面板输入配对码。授权后就能打开原会话、审批操作或使用远程终端。也可以从手机或浏览器连接。",
    ],
    en: [
      "Can I use a Windows PC to continue work on my Mac?",
      "Yes. Open Remote Access on the Mac and enter its pairing code in the device panel on Windows. Once authorized, you can open the original chat, approve actions or use the remote terminal. Phones and browsers can connect too.",
    ],
  },
  {
    "zh-CN": [
      "关掉控制端，任务会停吗？",
      "断开控制端后，已经启动的任务仍在原电脑上运行，遇到需要审批的操作会等待你确认。请让那台电脑保持唤醒、联网，并保持 Goswarm 运行。",
    ],
    en: [
      "Will my task stop if I disconnect?",
      "A running task stays on the host computer when you disconnect. It will wait for you if an action needs approval. Keep the host awake, online and running Goswarm.",
    ],
  },
  {
    "zh-CN": [
      "远程访问时，中继服务能看到代码和对话吗？",
      "设备之间的会话和附件经过端到端加密，中继只转发密文。已授权的设备可以读取内容，请只配对你信任的设备。Agent 发送给模型服务商的数据取决于该工具的配置。",
    ],
    en: [
      "Can a relay read my code or conversations?",
      "Chats and attachments are encrypted end to end between devices. Relays only forward encrypted data. Authorized devices can read the content, so only pair devices you trust. Each agent’s settings determine what it sends to its model provider.",
    ],
  },
  {
    "zh-CN": [
      "需要自己部署服务器吗？",
      "不用。本机开发直接打开项目即可，跨设备连接可以使用 Goswarm 官方服务。如需自行管理设备连接，也可以通过 Cloudflare Worker、Docker 或 VPS 自建服务。",
    ],
    en: [
      "Do I need to run my own server?",
      "No. Open a project to work locally, or use the hosted Goswarm service to connect devices. If you need to manage connections yourself, you can deploy a Cloudflare Worker, use Docker or run the server on a VPS.",
    ],
  },
];

export function homeFaq(lang: Locale) {
  return questions.map((entry) => entry[lang]);
}
