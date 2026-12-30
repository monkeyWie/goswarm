// Shared by the account page and the standalone admin console.
export function confirmAction(title, action, detail = "", copyValue) {
  if (document.querySelector(".action-confirmation"))
    return Promise.resolve(false);
  const dialog = document.createElement("dialog");
  dialog.className = "action-confirmation";
  dialog.setAttribute("aria-labelledby", "confirmation-title");
  dialog.innerHTML = `<form method="dialog">
    <div class="confirmation-message"><h2 id="confirmation-title"></h2></div>
    <div class="confirmation-actions"><button value="cancel" autofocus>取消</button><button value="accept"></button></div>
  </form>`;
  const message = dialog.querySelector(".confirmation-message");
  message.querySelector("h2").textContent = title;
  if (detail) {
    const text = document.createElement("p");
    text.id = "confirmation-detail";
    text.textContent = detail;
    message.append(text);
    dialog.setAttribute("aria-describedby", text.id);
  }
  const accept = dialog.querySelector('[value="accept"]');
  accept.textContent = action;
  if (copyValue !== undefined) {
    const input = document.createElement("input");
    input.readOnly = true;
    input.value = copyValue;
    input.setAttribute("aria-label", title);
    input.autofocus = true;
    input.onfocus = () => input.select();
    message.append(input);
    dialog.querySelector('[value="cancel"]').remove();
  }
  const trigger = document.activeElement;
  document.body.append(dialog);
  return new Promise((resolve) => {
    dialog.onclose = () => {
      dialog.remove();
      if (
        trigger instanceof HTMLElement &&
        trigger.isConnected &&
        document.activeElement === document.body
      )
        trigger.focus({ preventScroll: true });
      resolve(dialog.returnValue === "accept");
    };
    dialog.showModal();
  });
}
