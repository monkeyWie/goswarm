import { createFileRoute } from "@tanstack/react-router";
import { marketingHead } from "../lib/seo";
import { Landing } from "../components/landing";
import "../components/home.css";
export const Route = createFileRoute("/zh-CN")({
  component: Landing,
  head: () => marketingHead("zh-CN", "/"),
});
