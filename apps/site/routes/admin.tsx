import { createFileRoute } from "@tanstack/react-router";
import { systemHead } from "../lib/route";
import Page from "../app/admin";
export const Route = createFileRoute("/admin")({
  component: Page,
  head: systemHead,
});
