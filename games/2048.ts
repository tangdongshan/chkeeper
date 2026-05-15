#!/usr/bin/env tsx
/**
 * 2048 - 终端版经典数字合并游戏
 *
 * 操作:
 *   ↑ ↓ ← → 或 WASD  移动方块
 *   Q                   退出
 *   R                   重新开始
 *
 * 运行: npx tsx games/2048.ts
 */

import * as readline from "node:readline";
import { stdin, stdout } from "node:process";

// ---------- 类型定义 ----------

type Grid = number[][];
type Direction = "up" | "down" | "left" | "right";

// ---------- 颜色表 ----------

const TILE_COLORS: Record<number, [string, string]> = {
  0: ["\x1b[90m", "\x1b[0m"], // 空位 - 灰色
  2: ["\x1b[97m\x1b[1m", "\x1b[0m"], // 亮白
  4: ["\x1b[97m\x1b[1m", "\x1b[0m"], // 亮白
  8: ["\x1b[38;5;208m\x1b[1m", "\x1b[0m"], // 橙色
  16: ["\x1b[38;5;202m\x1b[1m", "\x1b[0m"], // 深橙
  32: ["\x1b[31m\x1b[1m", "\x1b[0m"], // 红色
  64: ["\x1b[31m\x1b[1m", "\x1b[0m"], // 红色
  128: ["\x1b[33m\x1b[1m", "\x1b[0m"], // 黄色
  256: ["\x1b[33m\x1b[1m", "\x1b[0m"], // 黄色
  512: ["\x1b[33m\x1b[1m", "\x1b[0m"], // 黄色
  1024: ["\x1b[36m\x1b[1m", "\x1b[0m"], // 青色
  2048: ["\x1b[32m\x1b[1m", "\x1b[0m"], // 绿色 💎
};

const BG_COLORS: Record<number, string> = {
  0: "\x1b[48;5;236m",
  2: "\x1b[48;5;238m",
  4: "\x1b[48;5;240m",
  8: "\x1b[48;5;130m",
  16: "\x1b[48;5;166m",
  32: "\x1b[48;5;160m",
  64: "\x1b[48;5;124m",
  128: "\x1b[48;5;184m",
  256: "\x1b[48;5;178m",
  512: "\x1b[48;5;172m",
  1024: "\x1b[48;5;37m",
  2048: "\x1b[48;5;34m",
};

const RESET = "\x1b[0m";
const CLEAR = "\x1b[2J\x1b[H";
const HIDE_CURSOR = "\x1b[?25l";
const SHOW_CURSOR = "\x1b[?25h";

// ---------- 游戏状态 ----------

let grid: Grid;
let score: number;
let bestScore: number;
let gameOver: boolean;
let won: boolean;
let moved: boolean;

// ---------- 工具函数 ----------

/** 创建空的 4x4 网格 */
function createGrid(): Grid {
  return Array.from({ length: 4 }, () => Array(4).fill(0));
}

/** 在空位上随机生成 2 (90%) 或 4 (10%) */
function spawnTile(): void {
  const empty: [number, number][] = [];
  for (let r = 0; r < 4; r++) {
    for (let c = 0; c < 4; c++) {
      if (grid[r][c] === 0) empty.push([r, c]);
    }
  }
  if (empty.length === 0) return;
  const [r, c] = empty[Math.floor(Math.random() * empty.length)];
  grid[r][c] = Math.random() < 0.9 ? 2 : 4;
}

/** 压缩一行：移除零，合并相邻相同数字（仅一次），填充零 */
function slideRow(row: number[]): { newRow: number[]; gained: number } {
  // 过滤出非零值
  let tiles = row.filter((v) => v !== 0);
  let gained = 0;

  // 合并
  for (let i = 0; i < tiles.length - 1; i++) {
    if (tiles[i] === tiles[i + 1]) {
      tiles[i] *= 2;
      gained += tiles[i];
      tiles[i + 1] = 0;
      i++; // 跳过下一个
    }
  }

  // 再次过滤，补齐 4 个
  tiles = tiles.filter((v) => v !== 0);
  while (tiles.length < 4) tiles.push(0);

  return { newRow: tiles, gained };
}

/** 检查移动是否改变了网格 */
function gridChanged(old: Grid, next: Grid): boolean {
  for (let r = 0; r < 4; r++) {
    for (let c = 0; c < 4; c++) {
      if (old[r][c] !== next[r][c]) return true;
    }
  }
  return false;
}

/** 提取一列 */
function getCol(c: number): number[] {
  return [grid[0][c], grid[1][c], grid[2][c], grid[3][c]];
}

/** 写入一列 */
function setCol(c: number, col: number[]): void {
  for (let r = 0; r < 4; r++) grid[r][c] = col[r];
}

/** 翻转行（用于 down 和 right 方向） */
function reverseRows(g: number[][]): number[][] {
  return g.map((row) => [...row].reverse());
}

/** 转置（用于 up 和 down 方向） */
function transpose(g: number[][]): number[][] {
  const result = createGrid();
  for (let r = 0; r < 4; r++) {
    for (let c = 0; c < 4; c++) {
      result[r][c] = g[c][r];
    }
  }
  return result;
}

// ---------- 移动逻辑 ----------

function move(dir: Direction): number {
  const oldGrid = grid.map((row) => [...row]);
  let totalGained = 0;

  // 统一处理：将所有方向转化为「向左滑动」
  let workGrid: number[][] = grid.map((row) => [...row]);

  if (dir === "right") {
    // 右 = 翻转 -> 左滑 -> 翻转回来
    workGrid = reverseRows(workGrid);
  } else if (dir === "up") {
    // 上 = 转置 -> 左滑 -> 转置回来
    workGrid = transpose(workGrid);
  } else if (dir === "down") {
    // 下 = 转置 -> 翻转 -> 左滑 -> 翻转 -> 转置回来
    workGrid = transpose(workGrid);
    workGrid = reverseRows(workGrid);
  }

  // 左滑每一行
  for (let r = 0; r < 4; r++) {
    const { newRow, gained } = slideRow(workGrid[r]);
    workGrid[r] = newRow;
    totalGained += gained;
  }

  // 反向变换回原方向
  if (dir === "right") {
    workGrid = reverseRows(workGrid);
  } else if (dir === "up") {
    workGrid = transpose(workGrid);
  } else if (dir === "down") {
    workGrid = reverseRows(workGrid);
    workGrid = transpose(workGrid);
  }

  grid = workGrid;
  moved = gridChanged(oldGrid, grid);

  if (moved) {
    spawnTile();
    score += totalGained;
    if (score > bestScore) bestScore = score;
  }

  return totalGained;
}

// ---------- 游戏状态检查 ----------

/** 检查是否还能移动 */
function canMove(): boolean {
  // 有空位
  for (let r = 0; r < 4; r++) {
    for (let c = 0; c < 4; c++) {
      if (grid[r][c] === 0) return true;
    }
  }
  // 相邻相等
  for (let r = 0; r < 4; r++) {
    for (let c = 0; c < 4; c++) {
      if (c < 3 && grid[r][c] === grid[r][c + 1]) return true;
      if (r < 3 && grid[r][c] === grid[r + 1][c]) return true;
    }
  }
  return false;
}

/** 检查是否到达 2048 */
function hasWon(): boolean {
  for (let r = 0; r < 4; r++) {
    for (let c = 0; c < 4; c++) {
      if (grid[r][c] >= 2048) return true;
    }
  }
  return false;
}

// ---------- 渲染 ----------

function tileColor(tile: number): string {
  return TILE_COLORS[tile]?.[0] ?? "\x1b[97m";
}

function tileBg(tile: number): string {
  return BG_COLORS[tile] ?? "\x1b[48;5;236m";
}

function draw(): void {
  stdout.write(CLEAR);

  // 标题
  console.log("  ╔══════════════════════╗");
  console.log("  ║     🎮 2048  🎮     ║");
  console.log("  ╚══════════════════════╝\n");

  // 分数
  const scoreStr = `  Score: ${score}`;
  const bestStr = `Best: ${bestScore}`;
  console.log(`  ${scoreStr}${" ".repeat(18 - scoreStr.length + 2)}${bestStr}\n`);

  // 网格
  const topBorder = "  ┌──────┬──────┬──────┬──────┐";
  const midBorder = "  ├──────┼──────┼──────┼──────┤";
  const botBorder = "  └──────┴──────┴──────┴──────┘";

  console.log(topBorder);
  for (let r = 0; r < 4; r++) {
    const cells: string[] = [];
    for (let c = 0; c < 4; c++) {
      const v = grid[r][c];
      const num = v === 0 ? "·" : String(v);
      const padding = " ".repeat(Math.max(0, 4 - num.length));
      cells.push(`${tileBg(v)}${tileColor(v)}${padding}${num}${RESET}`);
    }
    console.log(`  │ ${cells.join(" │ ")} │`);
    if (r < 3) console.log(midBorder);
  }
  console.log(botBorder);

  // 操作提示
  console.log("\n  ↑↓←→ / WASD  移动    R  重新开始    Q  退出");

  // 状态信息
  if (won) {
    console.log("\n  🎉  恭喜！你达到了 2048！继续挑战更高分吧！");
  }
  if (gameOver) {
    console.log("\n  💀  游戏结束！按 R 重新开始");
  }
}

// ---------- 游戏流程 ----------

function initGame(): void {
  grid = createGrid();
  score = 0;
  gameOver = false;
  won = false;
  moved = false;
  spawnTile();
  spawnTile();
}

function handleMove(dir: Direction): void {
  if (gameOver) return;
  move(dir);

  if (moved && !won && hasWon()) {
    won = true;
  }

  if (!canMove()) {
    gameOver = true;
  }
}

// ---------- 键盘输入 ----------

function setupInput(): void {
  readline.emitKeypressEvents(stdin);
  if (stdin.isTTY) stdin.setRawMode(true);
  stdout.write(HIDE_CURSOR);

  stdin.on("keypress", (_str, key) => {
    if (key.ctrl && key.name === "c") {
      cleanup();
      process.exit(0);
    }

    switch (key.name) {
      case "up":
      case "w":
        handleMove("up");
        break;
      case "down":
      case "s":
        handleMove("down");
        break;
      case "left":
      case "a":
        handleMove("left");
        break;
      case "right":
      case "d":
        handleMove("right");
        break;
      case "r":
        initGame();
        break;
      case "q":
        cleanup();
        process.exit(0);
    }

    draw();

    if (gameOver) {
      // 游戏结束，什么也不做，等待 R 或 Q
    }
  });
}

function cleanup(): void {
  stdout.write(SHOW_CURSOR);
  stdout.write(CLEAR);
  if (stdin.isTTY) stdin.setRawMode(false);
  stdin.removeAllListeners("keypress");
  console.log(`\n  👋 再见！最终得分: ${score}\n`);
}

// ---------- 入口 ----------

function main(): void {
  // 尝试加载历史最高分
  try {
    const fs = require("node:fs");
    const path = require("node:path");
    const scoreFile = path.join(__dirname, ".2048_best");
    if (fs.existsSync(scoreFile)) {
      bestScore = parseInt(fs.readFileSync(scoreFile, "utf-8"), 10) || 0;
    } else {
      bestScore = 0;
    }
    // 保存最高分
    const saveBest = () => {
      fs.writeFileSync(scoreFile, String(bestScore), "utf-8");
    };
    process.on("exit", saveBest);
    process.on("SIGINT", () => {
      saveBest();
      process.exit(0);
    });
  } catch {
    bestScore = 0;
  }

  initGame();
  setupInput();
  draw();

  console.log("\n  按方向键或 WASD 开始游戏！\n");
}

main();
