import {Call, Events} from "/wails/runtime.js";

const call = (name, ...args) => Call.ByName("main.MountService." + name, ...args);
const form = document.querySelector("form");
const repository = document.querySelector("#repository");
const mountPoint = document.querySelector("#mountPoint");
const status = document.querySelector("#status");
const reveal = document.querySelector("#reveal");
const unmount = document.querySelector("#unmount");
let mounted = false;

function message(text, isError = false) {
  status.textContent = text;
  status.classList.toggle("error", isError);
}
async function run(action) {
  const buttons = Array.from(form.querySelectorAll("button"));
  buttons.forEach(button => button.disabled = true);
  try { await action(); }
  catch (error) { message(error.message || String(error), true); }
  finally {
    buttons.forEach(button => button.disabled = false);
    reveal.disabled = !mounted;
    unmount.disabled = !mounted;
  }
}
form.addEventListener("submit", event => {
  event.preventDefault();
  run(async () => {
    message("Mounting…");
    const path = await call("Mount", repository.value, mountPoint.value);
    mounted = true;
    message("Mounted read-only at " + path);
  });
});
document.querySelector("#unmount").addEventListener("click", () => run(async () => {
  await call("Unmount");
  mounted = false;
  message("Unmounted.");
}));
reveal.addEventListener("click", () => run(() => call("Reveal")));
for (const button of form.querySelectorAll("[data-choose]")) {
  button.addEventListener("click", () => run(async () => {
    const path = await call("ChooseFolder");
    if (path) document.getElementById(button.dataset.choose).value = path;
  }));
}
Events.On("gitfs:status", event => {
  const [text, isError] = event.data;
  if (!isError) {
    mounted = false;
    reveal.disabled = true;
    unmount.disabled = true;
  }
  message(text, isError);
});


const pprof = document.querySelector("#pprof");
const profileAddress = document.querySelector("#profile-address");
const profileURL = document.querySelector("#profile-url");
const profileStatus = document.querySelector("#profile-status");
const profileCall = (name, ...args) => Call.ByName("main.ProfileService." + name, ...args);
function showProfile(url) {
  pprof.checked = Boolean(url);
  profileAddress.hidden = !url;
  profileURL.value = url;
}
async function setProfile(enabled) {
  pprof.disabled = true;
  profileStatus.textContent = "";
  try {
    showProfile(await profileCall("SetEnabled", enabled));
  } catch (error) {
    showProfile(await profileCall("ProfileURL").catch(() => ""));
    profileStatus.textContent = error.message || String(error);
  } finally {
    pprof.disabled = false;
  }
}
pprof.addEventListener("change", () => setProfile(pprof.checked));
profileURL.addEventListener("focus", () => profileURL.select());
profileCall("ProfileURL").then(showProfile).catch(error => {
  profileStatus.textContent = error.message || String(error);
}).finally(() => { pprof.disabled = false; });
