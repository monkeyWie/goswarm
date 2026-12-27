import { pageMetadata, marketingMeta } from "../../../lib/seo";
import { translate, isLocale } from "../../../lib/i18n";
import { notFound } from "next/navigation";

import { SiteShell } from "../../../components/site";
import { PricingCards } from "../../../components/pricing";

export default async function Pricing({
  params,
}: {
  params: Promise<{ lang: string }>;
}) {
  const { lang } = await params;
  if (!isLocale(lang)) notFound();
  const t = translate(lang);
  const questions = [
    [
      t("Free 和 Pro 的区别是什么？"),
      t(
        "Free 提供设备同步与 P2P 直连；Pro 提供更多设备空间和官方加密中继。各方案的额度与价格见上方卡片。",
      ),
    ],
    [
      t("设备与 Agent 怎么计数？"),
      t(
        "设备额度按被控电脑计算，手机与浏览器控制端不占名额。Codex App 和 CLI 合并计为一个 Codex 产品。",
      ),
    ],
    [
      t("免费直连失败了怎么办？"),
      t(
        "可以选择提供官方加密中继的方案，或部署自己的Worker，为设备提供备用连接路径。",
      ),
    ],
    [
      t("自建真的是免费的吗？"),
      t(
        "自建软件不收订阅费，也不执行官方商业配额；但 Cloudflare Worker、DO、D1 与探测服务器仍受你云账号的资源限额及计费影响。",
      ),
    ],
    [
      t("包含 Codex 或其他模型费用吗？"),
      t(
        "不包含。你需要自行安装 Agent、登录模型账号，并承担对应模型服务或 API 的费用。Goswarm 是连接和会话控制工具，不提供模型算力。",
      ),
    ],
    [
      t("订阅后会改变本地 Agent 的权限吗？"),
      t(
        "不会替你自动批准 Agent 的工具请求，也不会把本地 Agent 变成云托管。服务权益控制远程连接和资源额度；Agent 自己的权限与审批仍按原有规则处理。",
      ),
    ],
  ];
  return (
    <SiteShell>
      <main id="main">
        <header className="plan-intro site-width">
          <h1>
            {lang === "en" ? "Plans for your devices" : "选择适合你的连接方案"}
          </h1>
          <p>
            {lang === "en"
              ? "Start with a direct connection. Add encrypted relay for networks that block it."
              : "免费使用 P2P 直连。网络不支持直连时，Pro 可自动切换到加密中继。"}
          </p>
        </header>
        <section className="site-width pricing-section">
          <PricingCards />
        </section>
        <section className="site-section site-width faq-section">
          <span className="site-eyebrow">COMMON QUESTIONS</span>
          <h2>{t("选择之前，你可能想了解。")}</h2>
          {questions.map(([q, a]) => (
            <details key={q}>
              <summary>
                {q}
                <span>+</span>
              </summary>
              <p>{a}</p>
            </details>
          ))}
        </section>
      </main>
    </SiteShell>
  );
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ lang: string }>;
}) {
  const { lang } = await params;
  if (!isLocale(lang)) notFound();
  const [title, description] = marketingMeta["/pricing"][lang];
  return pageMetadata(lang, "/pricing", title, description);
}
