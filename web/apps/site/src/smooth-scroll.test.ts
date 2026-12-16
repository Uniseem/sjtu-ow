import { expect, test } from "vitest"
import {
  clampWheelStep,
  classifyWheelInput,
  dampScroll,
  inspectWheelTarget,
  MAX_WHEEL_STEP,
  normalizeWheelDelta,
  TRACKPAD_LAMBDA,
  WHEEL_LAMBDA,
} from "./smooth-scroll"

test("wheel delta normalizes line and page modes cleanly", () => {
  expect(normalizeWheelDelta({ deltaY: 120, deltaMode: 0 })).toBe(120)
  expect(normalizeWheelDelta({ deltaY: 3, deltaMode: 1, lineHeight: 40 })).toBe(120)
  expect(normalizeWheelDelta({ deltaY: 1, deltaMode: 2, pageHeight: 1000 })).toBe(850)
  expect(normalizeWheelDelta({ deltaY: Number.NaN, deltaMode: 0 })).toBe(0)
})

test("wheel classifier gives heavy weighted lambda to mouse wheels and responsive calm lambda to trackpads", () => {
  expect(classifyWheelInput(0, 100)).toBe("wheel")
  expect(classifyWheelInput(1, 3)).toBe("wheel")
  expect(classifyWheelInput(0, 12)).toBe("trackpad")
  expect(WHEEL_LAMBDA).toBeLessThan(TRACKPAD_LAMBDA)
  expect(clampWheelStep(1000, "wheel")).toBe(MAX_WHEEL_STEP)
  expect(clampWheelStep(-1000, "trackpad")).toBe(-MAX_WHEEL_STEP)
})

test("exponential scroll damping is frame-rate independent and moves smoothly toward target without overshoot", () => {
  // 0.5s simulated at 60Hz (30 frames) vs 120Hz (60 frames) must converge to the same weighted curve.
  let y60 = 0
  for (let i = 0; i < 30; i++) y60 = dampScroll(y60, 400, WHEEL_LAMBDA, 1 / 60)

  let y120 = 0
  for (let i = 0; i < 60; i++) y120 = dampScroll(y120, 400, WHEEL_LAMBDA, 1 / 120)

  expect(Math.abs(y60 - y120)).toBeLessThan(0.5)
  // After 0.5s with heavy damping (lambda ~ 3.6), ~83% settled (around 334px) — never instantaneous 400px jump!
  expect(y60).toBeGreaterThan(280)
  expect(y60).toBeLessThan(365)

  // First 16ms frame after a 100px tick only moves ~6% (heavy weighted onset, not abrupt snap)
  const firstFrame = dampScroll(0, 100, WHEEL_LAMBDA, 1 / 60)
  expect(firstFrame).toBeGreaterThan(3)
  expect(firstFrame).toBeLessThan(10)
})

test("nested scrollable containers and open modals are respected instead of hijacked", () => {
  const mkEl = (props: Record<string, unknown>) => ({
    tagName: "DIV",
    getAttribute: (k: string) => (k === "aria-modal" ? String(props.ariaModal ?? "") : null),
    hasAttribute: () => false,
    ...props,
  })
  const root = mkEl({ tagName: "HTML", parentElement: null }) as unknown as Element

  // Inner box with room to scroll down lets native scroll handle deltaY > 0
  const innerBox = mkEl({
    scrollHeight: 600,
    clientHeight: 200,
    scrollTop: 50,
    parentElement: root,
  }) as unknown as Element
  expect(
    inspectWheelTarget(innerBox, 80, root, () => ({ overflowY: "auto", overflow: "auto" })),
  ).toBe("inner")

  // Inner box already at bottom boundary passes scroll cleanly to page
  const innerAtBottom = mkEl({
    scrollHeight: 600,
    clientHeight: 200,
    scrollTop: 400,
    parentElement: root,
  }) as unknown as Element
  expect(
    inspectWheelTarget(innerAtBottom, 80, root, () => ({ overflowY: "auto", overflow: "auto" })),
  ).toBe("page")

  // Inside an open modal dialog that cannot scroll: block background page scroll
  const modalBox = mkEl({
    ariaModal: "true",
    scrollHeight: 200,
    clientHeight: 200,
    scrollTop: 0,
    parentElement: root,
  }) as unknown as Element
  expect(
    inspectWheelTarget(modalBox, 80, root, () => ({ overflowY: "visible", overflow: "visible" })),
  ).toBe("modal")
})
