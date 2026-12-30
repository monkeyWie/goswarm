"use client";
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Mail, X, ArrowLeft } from "lucide-react";
import { Button } from "./ui";
import { BrandMark } from "./brand-mark";
import { EmailSignIn } from "./email-sign-in";
import { api } from "./account-api";
import { friendlyAccountError } from "./errors";
import google from "../../../internal/brandicons/google.json";
import icons from "../../../internal/brandicons/paths.json";

export type LoginOptions = {
  legal?: { terms: string; privacy: string };
  googleLogin?: boolean;
  githubLogin?: boolean;
  english?: boolean;
};

export function AccountDialog({
  title,
  onDismiss,
  children,
  english = false,
  locked = false,
}: {
  title: string;
  onDismiss: () => void;
  children: ReactNode;
  english?: boolean;
  locked?: boolean;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return (
    <dialog
      className="account-dialog"
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        if (!locked) onDismiss();
      }}
      onClick={(e) => {
        if (!locked && e.target === e.currentTarget) onDismiss();
      }}
    >
      <div className="sign-in-panel">
        <button
          className="auth-close"
          type="button"
          aria-label={english ? "Close" : "关闭"}
          disabled={locked}
          onClick={onDismiss}
        >
          <X size={18} />
        </button>
        {children}
      </div>
    </dialog>
  );
}

export function LoginDialog({
  providers,
  legal,
  googleLogin,
  githubLogin,
  english = false,
  onDismiss,
  onSignedIn,
  callbackURL,
  error: externalError,
}: LoginOptions & {
  providers: string[];
  onDismiss: () => void;
  onSignedIn: () => Promise<void>;
  callbackURL?: string;
  error?: string;
}) {
  const [email, setEmail] = useState(false);
  const [busy, setBusy] = useState(false);
  const [authorizing, setAuthorizing] = useState("");
  const [error, setError] = useState("");
  const request = useRef<AbortController | null>(null);
  const title = english ? "Sign in or register" : "登录 / 注册";
  const methods = (["google", "github"] as const).filter(
    (p) =>
      providers.includes(p) && (p === "google" ? googleLogin : githubLogin),
  );
  const hasEmail =
    providers.includes("email") || providers.includes("password");
  useEffect(() => {
    const reset = () => {
      setAuthorizing("");
      setBusy(false);
    };
    window.addEventListener("pageshow", reset);
    return () => {
      window.removeEventListener("pageshow", reset);
      request.current?.abort();
    };
  }, []);
  async function emailLogin(
    action: "send" | "verify" | "password",
    address: string,
    secret: string,
  ) {
    const controller = new AbortController();
    request.current = controller;
    await api(
      "/api/account/email/" + action,
      {
        email: address,
        ...(action === "password"
          ? { password: secret }
          : action === "verify"
            ? { otp: secret }
            : {}),
      },
      controller.signal,
    );
    if (action !== "send" && !controller.signal.aborted) await onSignedIn();
  }
  async function social(provider: string) {
    const controller = new AbortController();
    request.current = controller;
    setError("");
    setBusy(true);
    setAuthorizing(provider);
    try {
      const result = await api<{ url?: string }>(
        "/api/auth/sign-in/social",
        { provider, callbackURL: callbackURL ?? location.href },
        controller.signal,
      );
      if (controller.signal.aborted) return;
      if (!result.url) throw new Error();
      location.assign(result.url);
    } catch (cause) {
      if (controller.signal.aborted) return;
      setBusy(false);
      setAuthorizing("");
      setError(
        english
          ? "Sign-in failed. Please try again."
          : friendlyAccountError(cause, "登录失败，请稍后重试。"),
      );
    }
  }
  return (
    <AccountDialog title={title} english={english} onDismiss={onDismiss}>
      {email ? (
        <>
          <button
            className="auth-back"
            type="button"
            disabled={busy}
            onClick={() => {
              setEmail(false);
              setError("");
            }}
            aria-label={english ? "Back to sign-in options" : "返回登录方式"}
          >
            <ArrowLeft size={19} />
          </button>
          <EmailSignIn
            english={english}
            methods={providers}
            busy={busy}
            setBusy={setBusy}
            request={emailLogin}
          />
        </>
      ) : (
        <>
          <div className="auth-title">
            <BrandMark size={34} />
            <h2>{title}</h2>
          </div>
          <div className="sign-in-methods">
            {hasEmail && (
              <Button
                variant="primary"
                disabled={busy}
                onClick={() => {
                  setError("");
                  setEmail(true);
                }}
              >
                <Mail size={19} aria-hidden />
                {english ? "Continue with email" : "使用邮箱登录"}
              </Button>
            )}
            {methods.map((p) => (
              <Button
                key={p}
                disabled={busy}
                aria-busy={authorizing === p}
                onClick={() => {
                  void social(p);
                }}
              >
                <svg
                  width="19"
                  height="19"
                  viewBox="0 0 24 24"
                  aria-hidden="true"
                >
                  {p === "google" ? (
                    google.map((part) => <path key={part.fill} {...part} />)
                  ) : (
                    <path className="github-mark" d={icons.github} />
                  )}
                </svg>
                {english ? "Continue with " : "使用 "}
                {p === "google" ? "Google" : "GitHub"}
                {english ? "" : " 登录"}
              </Button>
            ))}
            {!hasEmail && !methods.length && !externalError && (
              <p role="alert">
                {english
                  ? "Sign-in is currently unavailable."
                  : "登录配置尚未就绪，请稍后重试。"}
              </p>
            )}
          </div>
        </>
      )}
      {(externalError || error) && (
        <p className="account-message" role="alert">
          {externalError || error}
        </p>
      )}
      {legal && (
        <p className="account-legal">
          <a href={legal.terms} target="_blank" rel="noreferrer">
            {english ? "Terms of service" : "服务条款"}
          </a>{" "}
          ·{" "}
          <a href={legal.privacy} target="_blank" rel="noreferrer">
            {english ? "Privacy policy" : "隐私政策"}
          </a>
        </p>
      )}
    </AccountDialog>
  );
}
