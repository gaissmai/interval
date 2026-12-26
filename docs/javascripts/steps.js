// The steps of split, join, lookup and build as one figure. In the Markdown
// there is, written by docs/tools/genguide,
//
//	<div class="steps" markdown>
//	<div class="panel" markdown> the code </div>
//	<div data-lines="7-8" markdown> heading, picture, code excerpt, text </div>
//	...
//	</div>
//
// Here it gets the buttons Back and Next and shows one step at a time: the
// text, the picture, and the code with the lines that run highlighted. On
// GitHub, on paper and without JavaScript the steps stay a list, see
// extra.css.
(function () {
  "use strict";

  const calm = matchMedia("(prefers-reduced-motion: reduce)");

  function element(name, cls, ...content) {
    const e = document.createElement(name);
    e.className = cls;
    e.append(...content);
    return e;
  }

  // load returns the picture of a step: the svg, the places of its nodes by
  // id, and its edges. The svg goes into the page, not into an img, so that
  // its nodes can move.
  async function load(img) {
    const response = await fetch(img.src);
    if (!response.ok) throw new Error(`${img.src}: ${response.status}`);
    const svg = new DOMParser().parseFromString(await response.text(), "image/svg+xml").documentElement;
    svg.setAttribute("aria-label", img.alt);
    svg.querySelector("title").remove(); // it would be a tooltip

    const nodes = new Map();
    for (const g of svg.querySelectorAll("[data-id]")) {
      const [x, y] = g.getAttribute("transform").match(/[\d.]+/g).map(Number);
      nodes.set(g.dataset.id, { g, x, y });
    }
    const edges = [...svg.querySelectorAll("[data-from]")].map((line) => {
      const from = nodes.get(line.dataset.from);
      const to = nodes.get(line.dataset.to);
      // an edge starts below its parent and ends above the child
      return { line, below: line.getAttribute("y1") - from.y, above: line.getAttribute("y2") - to.y };
    });
    return { svg, nodes, edges };
  }

  // place puts the nodes of a picture on the way from where they were on the
  // screen before, t = 0, to their own places, t = 1. The edges follow the
  // nodes. It returns where the nodes are now, by id.
  function place({ nodes, edges }, before, t) {
    const at = new Map();
    for (const [id, node] of nodes) {
      const old = before.get(id) || node;
      const p = { x: old.x + (node.x - old.x) * t, y: old.y + (node.y - old.y) * t };
      node.g.setAttribute("transform", `translate(${p.x},${p.y})`);
      at.set(id, p);
    }
    for (const { line, below, above } of edges) {
      const from = at.get(line.dataset.from);
      const to = at.get(line.dataset.to);
      line.setAttribute("x1", from.x);
      line.setAttribute("y1", from.y + below);
      line.setAttribute("x2", to.x);
      line.setAttribute("y2", to.y + above);
    }
    return at;
  }

  function figure(div) {
    const steps = [...div.querySelectorAll("[data-lines]")];
    const panel = div.querySelector(".panel");
    const code = panel.querySelector("code");
    // null for a picture that can't be loaded
    const pictures = steps.map((step) => load(step.querySelector("img")).catch(() => null));
    let pos = 0;
    let places = new Map(); // where the nodes are on the screen, by id
    let timer = 0;
    let calls = 0; // of draw, only the last one may go on

    // The style of the svg must not reach the page, hence the shadow. A narrow
    // screen scrolls the picture, smaller the labels can't be read.
    const picture = element("div", "picture");
    const root = picture.attachShadow({ mode: "open" });
    const style = element("style", "", "svg { display: block; width: 100%; min-width: 460px; height: auto; }");

    // draw shows the picture of the current step, coming from the one before
    async function draw() {
      const step = pos;
      const call = ++calls;
      cancelAnimationFrame(timer); // the nodes stop where they are
      // no picture beside the text of another step; if the next one is
      // loaded already, this is never seen
      picture.style.visibility = "hidden";
      const next = await pictures[step];
      if (call !== calls) return; // clicked again while loading
      picture.style.visibility = "";

      const before = places;
      if (!next) {
        places = new Map();
        root.replaceChildren(style, steps[step].querySelector("img").cloneNode());
        return;
      }
      const start = performance.now();
      (function frame() {
        const t = calm.matches ? 1 : Math.min((performance.now() - start) / 500, 1);
        places = place(next, before, t * t * (3 - 2 * t));
        if (t < 1) timer = requestAnimationFrame(frame);
      })();
      root.replaceChildren(style, next.svg);
    }

    function show(i) {
      pos = i;
      steps.forEach((step, k) => step.classList.toggle("now", k === pos));
      const [first, last] = steps[pos].dataset.lines.split("-").map(Number);
      code.style.setProperty("--first", first - 1);
      code.style.setProperty("--count", last - first + 1);
      // disabled would lose the focus
      back.setAttribute("aria-disabled", pos === 0);
      next.textContent = pos === steps.length - 1 ? "Again" : "Next";
      count.textContent = `${pos + 1} / ${steps.length}`;
      draw();
    }

    // a link to a step, e.g. from the search, opens it
    function follow() {
      const target = document.getElementById(decodeURIComponent(location.hash.slice(1)));
      const i = steps.findIndex((step) => step.contains(target));
      if (i >= 0) show(i);
    }

    const back = element("button", "", "Back");
    const next = element("button", "", "Next");
    const count = element("span", "");
    back.type = next.type = "button";
    back.addEventListener("click", () => pos > 0 && show(pos - 1));
    next.addEventListener("click", () => show((pos + 1) % steps.length));

    const texts = element("div", "texts", ...steps);
    texts.setAttribute("aria-live", "polite");
    div.replaceChildren(
      element("div", "buttons", back, next, count),
      texts,
      element("div", "stage", picture, panel),
    );
    div.classList.add("live");
    show(0);
    follow();
    addEventListener("hashchange", follow);
  }

  document.querySelectorAll(".steps").forEach(figure);
})();
