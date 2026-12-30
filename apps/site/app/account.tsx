"use client";
import { legalLinks } from "../lib/legal";
import { AccountPage } from "@goswarm/account-ui";
import { supportEmail } from "../lib/contact";
import { SupportContact } from "../components/support-contact";
export default function Account() {
  return (
    <>
      <AccountPage
        legal={legalLinks("zh-CN")}
        googleLogin={import.meta.env.VITE_GOOGLE_LOGIN === "true"}
        githubLogin={import.meta.env.VITE_GITHUB_LOGIN === "true"}
      />
      {supportEmail() && (
        <footer className="account-support-footer">
          <SupportContact locale="zh-CN" />
        </footer>
      )}
    </>
  );
}
