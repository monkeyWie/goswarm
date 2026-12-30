"use client";
import { useEffect, useRef, useState } from "react";
import { Button } from "./ui";
import { friendlyAccountError } from "./errors";
import { KeyRound, Mail, RotateCw, Send } from "lucide-react";

const codeLength = 6;
const digits = (text: string) => text.normalize("NFKC").replace(/[^0-9]/g, "");

const domains = [
  "gmail.com",
  "qq.com",
  "163.com",
  "outlook.com",
  "icloud.com",
  "hotmail.com",
  "126.com",
  "foxmail.com",
  "yahoo.com",
  "proton.me",
];

function EmailInput({
  english,
  value,
  disabled,
  onChange,
}: {
  english: boolean;
  value: string;
  disabled: boolean;
  onChange: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const [layout, setLayout] = useState<{
    placement: "bottom" | "top";
    maxHeight?: number;
  }>({ placement: "bottom" });
  const inputRef = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLUListElement>(null);
  const [local, suffix = "", extra] = value.split("@");
  const candidates =
    !disabled && local && extra === undefined && !/\s/.test(value)
      ? domains.filter(
          (domain) =>
            domain.startsWith(suffix.toLowerCase()) &&
            suffix.length < domain.length &&
            local.length + 1 + domain.length <= 254,
        )
      : [];
  const options = open ? candidates : [];
  const expanded = options.length > 0;
  const activeIndex = expanded ? Math.min(active, options.length - 1) : 0;

  useEffect(() => {
    if (!expanded) return;
    const dialog = inputRef.current?.closest("dialog");
    const update = () => {
      const rect = inputRef.current?.getBoundingClientRect();
      if (!rect) return;
      const vv = window.visualViewport;
      const bounds = dialog?.getBoundingClientRect();
      const viewportTop = vv?.offsetTop ?? 0;
      const topEdge = Math.max(viewportTop, bounds?.top ?? 0);
      const bottomEdge = Math.min(
        viewportTop + (vv?.height ?? window.innerHeight),
        bounds?.bottom ?? Infinity,
      );
      const spaceAbove = Math.max(0, rect.top - topEdge - 12);
      const spaceBelow = Math.max(0, bottomEdge - rect.bottom - 12);
      const placement =
        spaceBelow < 160 && spaceAbove > spaceBelow ? "top" : "bottom";
      const room = placement === "top" ? spaceAbove : spaceBelow;
      const maxHeight = Math.min(198, Math.max(88, Math.floor(room)));
      setLayout((prev) =>
        prev.placement === placement && prev.maxHeight === maxHeight
          ? prev
          : { placement, maxHeight },
      );
    };
    update();
    const vv = window.visualViewport;
    dialog?.addEventListener("scroll", update);
    vv?.addEventListener("resize", update);
    vv?.addEventListener("scroll", update);
    window.addEventListener("resize", update);
    window.addEventListener("scroll", update, { passive: true });
    return () => {
      dialog?.removeEventListener("scroll", update);
      vv?.removeEventListener("resize", update);
      vv?.removeEventListener("scroll", update);
      window.removeEventListener("resize", update);
      window.removeEventListener("scroll", update);
    };
  }, [expanded]);

  function accept(address: string) {
    onChange(address);
    setOpen(false);
  }
  return (
    <div className="sign-in-address">
      <input
        ref={inputRef}
        id="sign-in-email"
        className="field"
        type="email"
        required
        autoComplete="email"
        autoCorrect="off"
        placeholder="name@example.com"
        disabled={disabled}
        value={value}
        role="combobox"
        aria-autocomplete="list"
        aria-expanded={expanded}
        aria-controls={expanded ? "email-options" : undefined}
        aria-activedescendant={
          expanded ? "email-option-" + activeIndex : undefined
        }
        onBlur={() => setOpen(false)}
        onChange={(e) => {
          onChange(e.target.value);
          setActive(0);
          setOpen(true);
          if (list.current) list.current.scrollTop = 0;
        }}
        onKeyDown={(e) => {
          if (e.nativeEvent.isComposing) return;
          if (!expanded) {
            if (
              (e.key === "ArrowDown" || e.key === "ArrowUp") &&
              candidates.length > 0
            ) {
              e.preventDefault();
              setOpen(true);
              setActive(e.key === "ArrowUp" ? candidates.length - 1 : 0);
            }
            return;
          }
          if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            e.preventDefault();
            const i =
              (activeIndex + (e.key === "ArrowUp" ? -1 : 1) + options.length) %
              options.length;
            setActive(i);
            list.current?.children[i]?.scrollIntoView({ block: "nearest" });
          } else if (e.key === "Enter" || (e.key === "Tab" && !e.shiftKey)) {
            e.preventDefault();
            accept(local + "@" + options[activeIndex]);
          } else if (e.key === "Escape") {
            e.preventDefault();
            setOpen(false);
          }
        }}
      />
      {expanded && (
        <ul
          id="email-options"
          role="listbox"
          ref={list}
          data-placement={layout.placement}
          style={layout.maxHeight ? { maxHeight: layout.maxHeight } : undefined}
          aria-label={english ? "Email suggestions" : "补全邮箱地址"}
        >
          {options.map((domain, i) => {
            const address = local + "@" + domain;
            return (
              <li
                key={domain}
                role="option"
                id={"email-option-" + i}
                aria-selected={activeIndex === i}
                onMouseMove={() => setActive(i)}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => accept(address)}
              >
                {address}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

function CodeInput({
  english,
  value,
  onChange,
  disabled,
}: {
  english: boolean;
  value: string;
  onChange: (value: string) => void;
  disabled: boolean;
}) {
  const ref = useRef<HTMLInputElement>(null);
  const [selection, setSelection] = useState([value.length, value.length]);
  useEffect(() => {
    ref.current?.focus();
  }, []);
  return (
    <div className="sign-in-code">
      {Array.from({ length: codeLength }, (_, i) => (
        <span
          key={i}
          aria-hidden="true"
          data-active={
            selection[0] === selection[1]
              ? i === Math.min(selection[0], codeLength - 1)
              : i >= selection[0] && i < selection[1]
          }
        >
          {value[i]}
        </span>
      ))}
      <input
        ref={ref}
        id="sign-in-code"
        aria-label={english ? "Enter verification code" : "输入验证码"}
        type="text"
        inputMode="numeric"
        autoComplete="one-time-code"
        dir="ltr"
        required
        pattern="[0-9]{6}"
        disabled={disabled}
        value={value}
        onSelect={(event) => {
          const field = event.currentTarget;
          setSelection([field.selectionStart ?? 0, field.selectionEnd ?? 0]);
        }}
        onClick={(event) => {
          const field = event.currentTarget;
          const cells = Array.from(
            field.parentElement!.querySelectorAll("span"),
          );
          const position = cells.findIndex(
            (cell) => event.clientX < cell.getBoundingClientRect().right,
          );
          const index = Math.min(
            position < 0 ? codeLength : position,
            value.length,
          );
          field.setSelectionRange(index, Math.min(index + 1, value.length));
        }}
        onPaste={(event) => {
          const pasted = digits(event.clipboardData.getData("text"));
          if (pasted.length < codeLength) return;
          event.preventDefault();
          onChange(pasted.slice(0, codeLength));
          requestAnimationFrame(() =>
            ref.current?.setSelectionRange(codeLength, codeLength),
          );
        }}
        onChange={(event) =>
          onChange(digits(event.target.value).slice(0, codeLength))
        }
      />
    </div>
  );
}

export function EmailSignIn({
  english,
  busy,
  setBusy,
  request,
  methods,
}: {
  english: boolean;
  busy: boolean;
  setBusy: (value: boolean) => void;
  methods: string[];
  request: (
    action: "send" | "verify" | "password",
    email: string,
    secret: string,
  ) => Promise<void>;
}) {
  useEffect(() => {
    document.getElementById("sign-in-email")?.focus();
  }, []);
  const [email, setEmail] = useState("");
  const [otp, setOtp] = useState("");
  const [password, setPassword] = useState("");
  const [step, setStep] = useState<"send" | "verify" | "password">(
    methods.includes("email") ? "send" : "password",
  );
  const [error, setError] = useState("");
  const inFlight = useRef(false);
  const [working, setWorking] = useState("");
  const validEmail =
    /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim()) &&
    email.trim().length <= 254;
  function changeStep(next: typeof step) {
    setStep(next);
    setError("");
    setOtp("");
    setPassword("");
  }
  async function submit(action: typeof step, code = otp) {
    if (
      inFlight.current ||
      busy ||
      !validEmail ||
      (action === "verify" && code.length !== codeLength) ||
      (action === "password" && !password)
    )
      return;
    setError("");
    inFlight.current = true;
    setBusy(true);
    setWorking(action);
    try {
      await request(
        action,
        email.trim(),
        action === "password" ? password : code,
      );
      if (action === "send") {
        changeStep("verify");
      }
    } catch (cause) {
      setError(
        english
          ? action === "send"
            ? "Could not send the code. Please try again."
            : action === "verify"
              ? "Check your code and try again."
              : "Check your email and password and try again."
          : friendlyAccountError(
              cause,
              action === "send"
                ? "验证码发送失败，请稍后重试。"
                : "登录失败，请稍后重试。",
            ),
      );
    } finally {
      inFlight.current = false;
      setWorking("");
      setBusy(false);
    }
  }
  return (
    <form
      className="email-sign-in"
      autoCapitalize="none"
      onSubmit={(event) => {
        event.preventDefault();
        void submit(step);
      }}
    >
      <h2>
        {step === "verify"
          ? english
            ? "Enter code"
            : "输入验证码"
          : english
            ? "Continue with email"
            : "邮箱登录"}
      </h2>
      {step === "verify" ? (
        <>
          <div className="sign-in-recipient">
            <span>{email.trim()}</span>
            <Button
              variant="ghost"
              size="small"
              disabled={busy}
              onClick={() => changeStep("send")}
            >
              {english ? "Change email" : "更换邮箱"}
            </Button>
          </div>
          <CodeInput
            english={english}
            value={otp}
            disabled={busy}
            onChange={(value) => {
              setOtp(value);
              setError("");
              if (value.length === codeLength) void submit("verify", value);
            }}
          />
        </>
      ) : (
        <>
          <div>
            <div className="sign-in-recipient">
              <label htmlFor="sign-in-email">
                {english ? "Email" : "邮箱地址"}
              </label>
              {step === "send" && (
                <Button
                  variant="ghost"
                  size="small"
                  disabled={busy || !validEmail}
                  onClick={() => changeStep("verify")}
                >
                  {english ? "I have a code" : "已有验证码"}
                </Button>
              )}
            </div>
            <EmailInput
              english={english}
              disabled={busy}
              value={email}
              onChange={(value) => {
                setEmail(value);
                setError("");
              }}
            />
          </div>
          {step === "password" && (
            <input
              id="sign-in-password"
              className="field"
              aria-label={english ? "Password" : "密码"}
              placeholder={english ? "Password" : "密码"}
              type="password"
              required
              autoComplete="current-password"
              disabled={busy}
              value={password}
              onChange={(e) => {
                setPassword(e.target.value);
                setError("");
              }}
            />
          )}
        </>
      )}
      {error && (
        <p className="account-message" role="alert">
          {error}
        </p>
      )}
      {step === "verify" ? (
        <div className="sign-in-methods">
          {working === "verify" ? (
            <div
              className="sign-in-progress"
              role="status"
              aria-label={english ? "Verifying" : "正在验证"}
            >
              <span className="button-spinner" />
            </div>
          ) : (
            <>
              <Button
                variant="ghost"
                disabled={busy}
                onClick={() => submit("send")}
              >
                <Send size={16} aria-hidden />{" "}
                {english ? "Resend code" : "重新发送"}
              </Button>
              {error && otp.length === codeLength && (
                <Button type="submit" disabled={busy}>
                  <RotateCw size={16} aria-hidden />{" "}
                  {english ? "Retry" : "重试"}
                </Button>
              )}
            </>
          )}
        </div>
      ) : (
        <>
          <Button
            type="submit"
            variant="primary"
            aria-busy={Boolean(working)}
            disabled={busy || !validEmail || (step === "password" && !password)}
          >
            {step === "send"
              ? english
                ? "Send code"
                : "发送验证码"
              : english
                ? "Sign in"
                : "登录"}
          </Button>
          <div className="sign-in-methods">
            {methods.includes("password") && methods.includes("email") && (
              <Button
                disabled={busy}
                onClick={() =>
                  changeStep(step === "password" ? "send" : "password")
                }
              >
                {step === "password" ? (
                  <>
                    <Mail size={16} aria-hidden />
                    {english ? "Use a code" : "验证码登录"}
                  </>
                ) : (
                  <>
                    <KeyRound size={16} aria-hidden />
                    {english ? "Use a password" : "密码登录"}
                  </>
                )}
              </Button>
            )}
          </div>
        </>
      )}
    </form>
  );
}
