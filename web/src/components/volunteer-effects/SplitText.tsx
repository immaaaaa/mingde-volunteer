// React Bits SplitText, adapted to the Web Animations API.
// https://github.com/DavidHDev/react-bits/tree/main/src/ts-default/TextAnimations/SplitText
// See ReactBits-LICENSE.md (MIT + Commons Clause). No GSAP dependency is required.
import { Fragment, useLayoutEffect, useMemo, useRef } from "react";
import "./SplitText.css";

export type SplitTextEffect = "rise" | "fade" | "blur" | "scale";
export type SplitTextType = "chars" | "words" | "lines";
export type SplitTextStaggerFrom = "start" | "center" | "end" | "random";
export type SplitTextHoverEffect = "lift" | "none";
export type SplitTextTrigger = "view" | "mount";

interface SplitTextProps {
  /** Copy to animate. `\n` starts a new line and is preserved as a line break. */
  text: string;
  className?: string;
  /** Entrance motion. Defaults to `rise`, the React Bits headline effect. */
  effect?: SplitTextEffect;
  /** Granularity of the staggered units. Defaults to `chars`. */
  splitType?: SplitTextType;
  /** Stagger between units, in milliseconds. */
  delay?: number;
  /** Duration of a single unit, in seconds. */
  duration?: number;
  /** Order in which units start animating. */
  staggerFrom?: SplitTextStaggerFrom;
  /** `view` waits until the heading is in the viewport; `mount` plays immediately. */
  trigger?: SplitTextTrigger;
  /** Hover feedback per unit. `lift` raises the unit under the pointer. */
  hoverEffect?: SplitTextHoverEffect;
  /** Replay the entrance after every pass. */
  loop?: boolean;
  /** Pause between loops, in seconds. */
  loopDelay?: number;
  /** Clip each unit and let it rise into view instead of fading in place. */
  mask?: boolean;
  threshold?: number;
  rootMargin?: string;
  textAlign?: "left" | "center" | "right";
  onLetterAnimationComplete?: () => void;
}

interface SplitToken {
  value: string;
  animated: boolean;
}

const EASING = "cubic-bezier(0.22, 0.61, 0.36, 1)";

function graphemes(value: string): string[] {
  if (typeof Intl !== "undefined" && "Segmenter" in Intl) {
    const segmenter = new Intl.Segmenter(undefined, { granularity: "grapheme" });
    return [...segmenter.segment(value)].map((part) => part.segment);
  }
  return Array.from(value);
}

function tokenize(line: string, splitType: SplitTextType): SplitToken[] {
  if (!line) return [];
  if (splitType === "lines") return [{ value: line, animated: true }];
  if (splitType === "words") {
    return line
      .split(/(\s+)/)
      .filter(Boolean)
      .map((value) => ({ value, animated: !/^\s+$/.test(value) }));
  }
  return graphemes(line).map((value) => ({ value, animated: !/^\s$/.test(value) }));
}

/** Deterministic shuffle so a re-render never reshuffles a `random` stagger. */
function seededOrder(count: number, seed: number): number[] {
  let state = seed || 1;
  const random = () => {
    state = (state * 1664525 + 1013904223) % 4294967296;
    return state / 4294967296;
  };
  return [...Array(count).keys()]
    .map((index) => ({ index, rank: random() }))
    .sort((a, b) => a.rank - b.rank)
    .map((entry) => entry.index);
}

function staggerOrder(count: number, from: SplitTextStaggerFrom, seed: number): number[] {
  const indexes = [...Array(count).keys()];
  switch (from) {
    case "end":
      return indexes.reverse();
    case "center": {
      const middle = (count - 1) / 2;
      return indexes.sort((a, b) => Math.abs(a - middle) - Math.abs(b - middle));
    }
    case "random":
      return seededOrder(count, seed);
    default:
      return indexes;
  }
}

function hashText(value: string): number {
  let hash = 2166136261;
  for (let index = 0; index < value.length; index += 1) {
    hash ^= value.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return hash >>> 0;
}

function buildKeyframes(effect: SplitTextEffect, mask: boolean): Keyframe[] {
  switch (effect) {
    case "fade":
      return [{ opacity: 0 }, { opacity: 1 }];
    case "blur":
      return [
        { opacity: 0, filter: "blur(10px)" },
        { opacity: 1, filter: "blur(0px)" },
      ];
    case "scale":
      return [
        { opacity: 0, transform: "scale(0.6)" },
        { opacity: 1, transform: "scale(1)" },
      ];
    default:
      return [
        { opacity: 0, transform: `translateY(${mask ? "110%" : "40px"})` },
        { opacity: 1, transform: "translateY(0)" },
      ];
  }
}

export default function SplitText({
  text,
  className,
  effect = "rise",
  splitType = "chars",
  delay = 50,
  duration = 1.25,
  staggerFrom = "start",
  trigger = "view",
  hoverEffect = "lift",
  loop = false,
  loopDelay = 1.5,
  mask = false,
  threshold = 0.1,
  rootMargin = "-100px",
  textAlign,
  onLetterAnimationComplete,
}: SplitTextProps) {
  const rootRef = useRef<HTMLSpanElement>(null);
  const completed = useRef(onLetterAnimationComplete);
  completed.current = onLetterAnimationComplete;
  const lines = useMemo(() => text.split("\n").map((line) => tokenize(line, splitType)), [text, splitType]);
  const seed = useMemo(() => hashText(text), [text]);

  useLayoutEffect(() => {
    const root = rootRef.current;
    if (!root) return;
    const tokens = [...root.querySelectorAll<HTMLElement>("[data-split-token]")];
    const motion = window.matchMedia("(prefers-reduced-motion: reduce)");
    const keyframes = buildKeyframes(effect, mask);
    let animations: Animation[] = [];
    let timer: ReturnType<typeof setTimeout> | undefined;
    let observer: IntersectionObserver | undefined;
    let played = false;
    let disposed = false;

    const settle = () => {
      for (const animation of animations) animation.cancel();
      animations = [];
      for (const token of tokens) {
        token.style.opacity = "";
        token.style.transform = "";
        token.style.filter = "";
      }
      root.dataset.splitState = "complete";
    };

    const finish = () => {
      settle();
      completed.current?.();
    };

    const play = () => {
      const order = staggerOrder(tokens.length, staggerFrom, seed);
      root.dataset.splitState = "running";
      animations = tokens.map((token, index) =>
        token.animate(keyframes, {
          duration: duration * 1000,
          delay: order[index] * delay,
          easing: EASING,
          fill: "both",
        }),
      );
      const last = animations[animations.length - 1];
      if (!last) {
        finish();
        return;
      }
      last.finished
        .then(() => {
          if (disposed) return;
          if (loop) {
            timer = setTimeout(() => {
              if (!disposed) play();
            }, loopDelay * 1000);
            return;
          }
          finish();
        })
        .catch(() => undefined);
    };

    if (motion.matches || !tokens.length || typeof tokens[0].animate !== "function") {
      played = true;
      finish();
      return () => {
        disposed = true;
        settle();
      };
    }

    if (trigger === "mount") {
      played = true;
      play();
    } else {
      for (const token of tokens) token.style.opacity = "0";
      root.dataset.splitState = "waiting";
      const ratio = Math.min(Math.max(threshold, 0), 1);
      observer = new IntersectionObserver(
        (entries) => {
          if (played || !entries.some((entry) => entry.isIntersecting && entry.intersectionRatio >= ratio)) return;
          played = true;
          observer?.disconnect();
          play();
        },
        { threshold: ratio, rootMargin },
      );
      // Wait for webfonts so the split units keep their final metrics.
      void document.fonts.ready.then(() => {
        if (!disposed && !played) observer?.observe(root);
      });
    }

    return () => {
      disposed = true;
      if (timer) clearTimeout(timer);
      observer?.disconnect();
      settle();
    };
  }, [text, seed, effect, splitType, delay, duration, staggerFrom, trigger, hoverEffect, loop, loopDelay, mask, threshold, rootMargin]);

  const rootClassName = [
    "school-split-text",
    hoverEffect === "lift" ? "school-split-lift" : "",
    mask ? "school-split-masked" : "",
    className ?? "",
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <span className={rootClassName} ref={rootRef} style={textAlign ? { display: "block", textAlign } : undefined}>
      <span className="mu-visually-hidden">{text.replace(/\n/g, " ")}</span>
      <span aria-hidden="true">
        {lines.map((line, lineIndex) => (
          <Fragment key={lineIndex}>
            {lineIndex > 0 && <br />}
            {line.map((token, tokenIndex) => {
              if (!token.animated) return <Fragment key={tokenIndex}>{token.value}</Fragment>;
              return (
                <span key={tokenIndex} className={mask ? "school-split-mask" : undefined}>
                  <span className="school-split-token" data-split-token>
                    {token.value}
                  </span>
                </span>
              );
            })}
          </Fragment>
        ))}
      </span>
    </span>
  );
}
