export function setupCinema(container, english, features) {
  const $ = (selector) => container.querySelector(selector);
  const all = (selector) => Array.from(container.querySelectorAll(selector));
  const controller = new AbortController();
  const { signal } = controller;
  let selected = 0;
  const translate = (zh, en) => (english ? en : zh);
  const icon = (name) =>
    '<svg aria-hidden="true"><use href="/studio/icons.svg#' +
    name +
    '"></use></svg>';
  function tool(index) {
    selected = index;
    all("#tool-list button").forEach((b, i) => {
      b.setAttribute("aria-expanded", i === index);
      b.nextElementSibling.hidden = i !== index;
    });
    const data = features[index];
    const target = $("#tools .film");
    target.dataset.film = data[0];
    loadClip(target);
  }
  all("#tool-list button").forEach(
    (button, i) => (button.onclick = () => tool(i)),
  );
  all("[data-deploy]").forEach(
    (tab) =>
      (tab.onclick = () => {
        all("[data-deploy]").forEach((b) => {
          b.setAttribute("aria-pressed", b === tab);
          $("#" + b.dataset.deploy).hidden = b !== tab;
        });
      }),
  );
  let copied;
  $("#copy").onclick = async () => {
    const code = $("code");
    clearTimeout(copied);
    try {
      await navigator.clipboard.writeText(code.textContent);
      $("#copied").textContent = translate("已复制", "Copied");
    } catch {
      window.getSelection().selectAllChildren(code);
      $("#copied").textContent = translate(
        "已选中，请手动复制",
        "Selected for copying",
      );
    }
    copied = setTimeout(() => ($("#copied").textContent = ""), 3000);
  };

  const dialog = $("dialog"),
    duet = $(".duet"),
    sync = $("#sync"),
    screens = all(".screens canvas");
  const seen = new Set();
  let stopped = matchMedia("(prefers-reduced-motion: reduce)").matches,
    enlarged = null;
  function loadClip(button) {
    const name = button.dataset.film;
    const prefix = ["console", "search"].includes(name)
      ? translate("zh-", "en-")
      : name === "swarm"
        ? translate("", "en-")
        : "";
    const v = button.querySelector("video"),
      src = "/studio/films/" + prefix + name + ".mp4";
    if (v.getAttribute("src") !== src) {
      v.src = src;
      v.muted = true;
    }
    if (seen.has(button)) playback(button);
  }
  function playback(el) {
    const v = el.querySelector("video"),
      active = dialog.open ? enlarged === el : seen.has(el);
    if (active && !document.hidden && !stopped) v.play().catch(() => {});
    else {
      v.pause();
      if (active && v.readyState === 0) v.load();
    }
  }
  const items = [duet, ...all(".film")];
  function update() {
    if (signal.aborted) return;
    items.forEach(playback);
    $("#pause").innerHTML = stopped
      ? icon("Play")
      : '<svg viewBox="0 0 20 20" fill="currentColor"><path d="M4 3h4v14H4zm8 0h4v14h-4z"/></svg>';
    $("#pause").ariaLabel = stopped
      ? translate("播放动画", "Play motion")
      : translate("暂停动画", "Pause motion");
  }
  $("#pause").onclick = () => {
    stopped = !stopped;
    update();
  };
  // The captured desktop toolbar predates the current wordmark.
  const mark = new Image();
  mark.onload = draw;
  mark.src = "/studio/mark.svg";
  function draw() {
    if (sync.readyState < 2) return;
    screens.forEach((c, i) =>
      c
        .getContext("2d")
        .drawImage(sync, i ? 1548 : 0, 0, c.width, 960, 0, 0, c.width, 960),
    );
    if (mark.naturalWidth) {
      const toolbar = screens[0].getContext("2d");
      toolbar.fillStyle = "#19191c";
      toolbar.fillRect(155, 14, 36, 36);
      toolbar.drawImage(mark, 158, 18, 30, 28);
    }
    const t = sync.currentTime;
    const [, cn, en] = [
      [0, "电脑发起任务", "Start on Mac"],
      [1.85, "手机同步收到任务", "The task appears on the phone"],
      [3.05, "同一个审批请求，两端同时可见", "One approval on both screens"],
      [5.7, "手机允许，电脑开始测试", "Approve on phone, run on Mac"],
      [7.1, "两端同步显示测试结果", "Results appear on both devices"],
      [8.7, "在手机上追加测试", "Request another test on the phone"],
      [10.75, "电脑收到追问", "The follow-up appears on Mac"],
      [12, "八项测试通过，两端同步更新", "Eight tests passed on both screens"],
    ].findLast(([at]) => at <= t);
    $(".cue span").textContent = translate(cn, en);
    duet.dataset.focus =
      t < 1.85
        ? "mac"
        : (t > 4.35 && t < 5.75) || (t >= 8.7 && t < 10.8)
          ? "phone"
          : "both";
  }
  sync.onloadeddata = sync.onseeked = draw;
  if (sync.requestVideoFrameCallback)
    sync.requestVideoFrameCallback(function frame() {
      if (signal.aborted) return;
      draw();
      sync.requestVideoFrameCallback(frame);
    });
  else sync.ontimeupdate = draw;
  function refreshMedia() {
    sync.src = "/studio/films/" + translate("zh", "en") + "-pair.mp4";
    sync.muted = true;
    all(".film").forEach(loadClip);
    update();
  }
  const watcher = new IntersectionObserver((changes) => {
    for (const { target, isIntersecting } of changes) {
      if (isIntersecting) seen.add(target);
      else seen.delete(target);
      playback(target);
    }
  });
  function expand(el) {
    const v = el.querySelector("video");
    if (dialog.open) {
      stopped = !stopped;
      update();
      return;
    }
    const section = el.closest("section");
    $("#modal-title").textContent =
      el === duet
        ? translate("双端同步", "Desktop and phone")
        : section.id === "tools"
          ? features[selected][english ? 3 : 2]
          : section.querySelector(".label").textContent.trim();
    slot.style.height = el.offsetHeight + "px";
    slot.style.margin = getComputedStyle(el).margin;
    el.after(slot);
    enlarged = el;
    $("#screening").append(el);
    dialog.showModal();
    stopped = false;
    v.currentTime = 0;
    requestAnimationFrame(update);
  }
  const slot = document.createElement("div");
  dialog.onclose = () => {
    slot.replaceWith(enlarged);
    enlarged = null;
    requestAnimationFrame(update);
  };
  $("#close").onclick = () => dialog.close();
  container.addEventListener(
    "click",
    (e) => {
      if (e.target === dialog) dialog.close();
      if (e.target.closest("[data-sync]")) expand(duet);
      const button = e.target.closest(".film,[data-demo],[data-picture]");
      if (button)
        expand(
          button.matches(".film")
            ? button
            : button.closest("section").querySelector(".film"),
        );
    },
    { signal },
  );
  all("[data-step]").forEach(
    (b, i) =>
      (b.onclick = () => {
        const v = $("#search video");
        v.currentTime = i * 2 + 0.08;
        if (!stopped) v.play().catch(() => {});
        v.scrollIntoView({ block: "nearest" });
      }),
  );
  $("#search video").ontimeupdate = (e) =>
    all("[data-step]").forEach((b, i) =>
      b.setAttribute(
        "aria-pressed",
        Math.floor(e.target.currentTime / 2) === i,
      ),
    );
  document.addEventListener("visibilitychange", update, { signal });
  refreshMedia();
  items.forEach((el) => watcher.observe(el));
  return () => {
    mark.onload = null;
    controller.abort();
    watcher.disconnect();
    clearTimeout(copied);
    items.forEach((item) => item.querySelector("video").pause());
  };
}
