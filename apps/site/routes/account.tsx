import { createFileRoute } from "@tanstack/react-router";
import { systemHead } from "../lib/route";
import Page from "../app/account";
export const Route = createFileRoute("/account")({
  component: Page,
  head: systemHead,
});
