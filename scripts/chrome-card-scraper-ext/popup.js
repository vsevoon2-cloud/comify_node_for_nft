const $ = (id) => document.getElementById(id);

function setStatus(s) {
  $("status").textContent = s;
}

function setRunButton(running) {
  const btn = $("btnRun");
  btn.textContent = running ? "Stop" : "Run";
  btn.classList.toggle("btn-primary", !running);
}

async function send(msg) {
  return await chrome.runtime.sendMessage(msg);
}

async function refresh() {
  const res = await send({ type: "GET_STATE" });
  setStatus(res.state.running ? "running" : "idle");
  setRunButton(res.state.running);
  $("logs").textContent = (res.state.logs || []).join("\n");
}

document.addEventListener("DOMContentLoaded", async () => {
  $("btnTest").addEventListener("click", async () => {
    $("btnTest").disabled = true;
    try {
      await send({ type: "TEST", limit: 5 });
    } finally {
      $("btnTest").disabled = false;
      await refresh();
    }
  });

  $("btnRun").addEventListener("click", async () => {
    const res = await send({ type: "GET_STATE" });
    if (res.state.running) {
      await send({ type: "STOP" });
    } else {
      await send({ type: "START" });
    }
    await refresh();
  });

  $("btnClear").addEventListener("click", async () => {
    await send({ type: "CLEAR_LOGS" });
    await refresh();
  });

  await refresh();
  setInterval(refresh, 750);
});

