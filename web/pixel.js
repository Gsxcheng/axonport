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
