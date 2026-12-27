import { pageMetadata, marketingMeta } from "../../lib/seo";
import { isLocale } from "../../lib/i18n";
import { notFound } from "next/navigation";
import { Landing } from "../../components/landing";
import "./home.css";
export default function Home() {
  return <Landing />;
}
export async function generateMetadata({
  params,
}: {
  params: Promise<{ lang: string }>;
}) {
  const { lang } = await params;
  if (!isLocale(lang)) notFound();
  const [title, description] = marketingMeta["/"][lang];
  return pageMetadata(lang, "/", title, description);
}
