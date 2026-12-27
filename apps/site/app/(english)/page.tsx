import Page, { generateMetadata as metadata } from "../[lang]/page";
export default function EnglishPage() {
  return <Page />;
}
export function generateMetadata() {
  return metadata({ params: Promise.resolve({ lang: "en" }) });
}
