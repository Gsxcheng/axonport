"use strict";
// Small pictures drawn as text: one letter is one square. The letters are colors
// of style.css (k ink, b blue, c the color of the text around it); a dot is
// nothing.
const PIXEL = {
  word: `
.kkkk..kk..kk..kkkk..kk..kk.bbbbb...bbbb..bbbbb..bbbbbb
kk..kk.kk..kk.kk..kk.kkk.kk.bb..bb.bb..bb.bb..bb...bb..
kk..kk..kkkk..kk..kk.kkkkkk.bb..bb.bb..bb.bb..bb...bb..
kkkkkk...kk...kk..kk.kk.kkk.bbbbb..bb..bb.bbbbb....bb..
kk..kk..kkkk..kk..kk.kk..kk.bb.....bb..bb.bb.bb....bb..
kk..kk.kk..kk.kk..kk.kk..kk.bb.....bb..bb.bb..bb...bb..
kk..kk.kk..kk..kkkk..kk..kk.bb......bbbb..bb..bb...bb..`,
  back: `
....cc
...cc.
..cc..
.cc...
..cc..
...cc.
....cc`,
  // the bar on the left
  plugins: `
..cc....cc..
..cc....cc..
..cc....cc..
cccccccccccc
c..........c
c..........c
c..........c
.c........c.
..cccccccc..
.....cc.....
.....cc.....
.....cc.....`,
  market: `
.ccccccccc.
.c.c.c.c.c.
ccccccccccc
c..cc.cc..c
.cc..c..cc.
.c.......c.
.c.ccc...c.
.c.c.c.c.c.
.c.c.c...c.
.c.c.c...c.
.ccccccccc.`,
  add: `
cccccccccccc
c..........c
c....cc....c
c....cc....c
c....cc....c
c.cccccccc.c
c.cccccccc.c
c....cc....c
c....cc....c
c....cc....c
c..........c
cccccccccccc`,
  star: `
......c......
.....ccc.....
.....ccc.....
ccccccccccccc
.ccccccccccc.
..ccccccccc..
...ccccccc...
...ccccccc...
..cccc.cccc..
..cc.....cc..`,
  access: `
.....cc.....
...cc..cc...
.cc......cc.
c..........c
c.......c..c
c......cc..c
c.c...cc...c
c.cc.cc....c
.c.ccc....c.
.c..c....c..
..cc...cc...
....ccc.....`,
  calls: `
cc..cccccccc
cc..cccccccc
............
............
cc..cccccccc
cc..cccccccc
............
............
cc..cccccc..
cc..cccccc..
............
............`,
  settings: `
............
....cc......
cccc..cccccc
cccc..cccccc
....cc......
............
......cc....
cccccc..cccc
cccccc..cccc
......cc....
............
............`,
  // the pages of plugins, and the shelves of the market
  builtin: `
cccccccccccc
c....cc....c
c....cc....c
cccccccccccc
c..........c
c...cccc...c
c..........c
c..........c
cccccccccccc`,
  discover: `
...cccccc...
.cc......cc.
.c.....cc.c.
c....ccc...c
c...cccc...c
c...ccc....c
c..cc......c
.c........c.
.cc......cc.
...cccccc...`,
  installed: `
....cc....
....cc....
....cc....
.cccccccc.
..cccccc..
...cccc...
....cc....
..........
cccccccccc`,
  find: `
..cccc....
.c....c...
c......c..
c......c..
c......c..
.c....c...
..cccccc..
......ccc.
.......ccc`,
  chev: `
c.....c
cc...cc
.cc.cc.
..ccc..
...c...`,
  right: `
c...
cc..
.cc.
..cc
.cc.
cc..
c...`,
  design: `
.....cc.....
...cc..cc...
.cc......cc.
c.cc....cc.c
c...cccc...c
c....cc....c
c....cc....c
c....cc....c
.cc..cc..cc.
...cccccc...
.....cc.....`,
  media: `
cccccccccccc
c.c......c.c
cccccccccccc
c..........c
c...cc.....c
c...cccc...c
c...cccc...c
c...cc.....c
cccccccccccc
c.c......c.c
cccccccccccc`,
  web: `
....cccc....
..cc.cc.cc..
.c..c..c..c.
.c..c..c..c.
cccccccccccc
c...c..c...c
c...c..c...c
cccccccccccc
.c..c..c..c.
.c..c..c..c.
..cc.cc.cc..
....cccc....`,
  docs: `
cccccccccccc
c..........c
cccccccccccc
c...c...c..c
cccccccccccc
c...c...c..c
cccccccccccc
c...c...c..c
cccccccccccc`,
  data: `
..cccccccc..
cc........cc
c..........c
cccccccccccc
c..........c
c..........c
cccccccccccc
c..........c
cc........cc
..cccccccc..`,
  chat: `
cccccccccccc
c..........c
c.cccccc...c
c..........c
c.cccccccc.c
c..........c
cccccc.ccccc
....c.c.....
....cc......
....c.......`,
  dev: `
............
...c....c...
..c..c...c..
.c...c....c.
c....c.....c
c...c......c
.c..c.....c.
..c.c....c..
...c....c...
............`,
  ai: `
..c..c..c..
..c..c..c..
ccccccccccc
c.........c
c.ccccccc.c
c.c.....c.c
c.c.....c.c
c.ccccccc.c
c.........c
ccccccccccc
..c..c..c..
..c..c..c..`,
  system: `
.cccc.......
c....c......
c.....ccccc.
c..........c
cccccccccccc
c..........c
c..........c
c..........c
c..........c
.cccccccccc.`,
  check: `
.......cc
......cc.
.....cc..
cc..cc...
.cccc....
..cc.....`,
};

// pixel draws one of them at a size for each square.
function pixel(name, size, cls) {
  const rows = (PIXEL[name]).trim().split("\n"), w = Math.max(...rows.map(r => r.length)), NS = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(NS, "svg"), shapes = {};
  rows.forEach((r, y) => {
    for (let x = 0; x < r.length;) { // one shape for squares side by side
      let n = 1;
      while (r[x + n] === r[x]) n++;
      if (r[x] !== ".") (shapes[r[x]] = shapes[r[x]] || []).push(`M${x} ${y}h${n}v1h-${n}z`);
      x += n;
    }
  });
  for (const [k, v] of Object.entries({ viewBox: `0 0 ${w} ${rows.length}`, width: w * size, height: rows.length * size, "shape-rendering": "crispEdges", "aria-hidden": "true", class: "px " + (cls || "") })) svg.setAttribute(k, v);
  for (const c in shapes) {
    const p = document.createElementNS(NS, "path");
    p.setAttribute("d", shapes[c].join("")); p.setAttribute("class", "p" + c);
    svg.append(p);
  }
  return svg;
}
