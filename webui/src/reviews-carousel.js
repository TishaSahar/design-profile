import { t } from "./locales.js";

// ── Review carousel ──────────────────────────────────────────────────────────
// Review cards sit in a row that scrolls sideways: swiped on touch screens, paged
// with the arrows by mouse. Like the project cards, the row also moves by itself:
// on a computer one second after the pointer rests on it, on a phone one second
// after scrolling stops with the row on screen. Past the last card comes the first.
const AUTOPLAY_DELAY = 1000; // ms before the first move
const AUTOPLAY_STEP = 4500; // ms per card: reviews take longer to read than photos
const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");
const canHover = matchMedia("(hover: hover) and (pointer: fine)");

let carousel = null; // the .reviews__carousel element
let timer = 0;
let playing = false;

const listOf = () => carousel.querySelector(".reviews__list");
const cardsOf = () => [...listOf().children];

// Distance from one card to the next.
function stride() {
  const [a, b] = cardsOf();
  if (!a) return 1;
  return b ? b.offsetLeft - a.offsetLeft : a.offsetWidth;
}

// How many cards fit side by side, and the last position the row can stop at.
function perView() {
  return Math.max(1, Math.round(listOf().clientWidth / stride()));
}
function lastIndex() {
  return Math.max(0, cardsOf().length - perView());
}

// The card at the left edge — or being slid to, so quick clicks during a slide
// count from where it is going.
function currentIndex() {
  return Number(carousel.dataset.index ?? 0);
}
function settledIndex() {
  return Math.min(lastIndex(), Math.round(listOf().scrollLeft / stride()));
}

function goTo(i) {
  const last = lastIndex();
  const target = i > last ? 0 : i < 0 ? last : i;
  // Neighbouring cards slide; the jump back to the start cuts.
  const smooth = !reducedMotion.matches && Math.abs(target - currentIndex()) === 1;
  carousel.dataset.index = target;
  syncIndicators();
  listOf().scrollTo({ left: target * stride(), behavior: smooth ? "smooth" : "auto" });
}

function syncIndicators() {
  const last = lastIndex();
  const i = Math.min(currentIndex(), last);
  // Nothing to page through when every card fits.
  carousel.classList.toggle("is-static", last === 0);
  const dots = carousel.querySelector(".reviews__dots");
  if (dots.children.length !== last + 1) {
    dots.innerHTML = Array.from({ length: last + 1 }, () => `<span class="reviews__dot"></span>`).join("");
  }
  [...dots.children].forEach((dot, n) => dot.classList.toggle("is-active", n === i));
  carousel.querySelector("[data-reviews-status]").textContent =
    last ? t("reviews_position", i + 1, cardsOf().length) : "";
}

function stopAutoplay() {
  clearTimeout(timer);
  playing = false;
}

function startAutoplay() {
  if (reducedMotion.matches || playing || !lastIndex()) return;
  playing = true;
  const tick = () => {
    // Pause while a dialog covers the page.
    if (!document.body.classList.contains("is-locked")) goTo(currentIndex() + 1);
    timer = setTimeout(tick, AUTOPLAY_STEP);
  };
  timer = setTimeout(tick, AUTOPLAY_DELAY);
}

// Phones: after scrolling stops, play the row if it is mostly on screen.
let scrollTimer = 0;
function onPageScroll() {
  if (canHover.matches || carousel.hidden) return;
  stopAutoplay();
  clearTimeout(scrollTimer);
  scrollTimer = setTimeout(() => {
    const box = listOf().getBoundingClientRect();
    const visible = Math.min(box.bottom, innerHeight) - Math.max(box.top, 0);
    if (visible >= box.height * 0.6) startAutoplay();
  }, 150);
}

// Sets up the carousel once; call syncReviewCarousel after redrawing the cards.
export function initReviewCarousel(root) {
  carousel = root;
  const list = listOf();

  root.querySelectorAll("[data-review-step]").forEach((btn) => btn.addEventListener("click", () => {
    stopAutoplay();
    goTo(currentIndex() + Number(btn.dataset.reviewStep));
  }));

  // After a swipe, take the card it stopped on.
  let settle = 0;
  list.addEventListener("scroll", () => {
    clearTimeout(settle);
    settle = setTimeout(() => {
      if (settledIndex() === currentIndex()) return;
      carousel.dataset.index = settledIndex();
      syncIndicators();
    }, 120);
  }, { passive: true });

  // A visitor swiping or using the keyboard takes over from autoplay.
  list.addEventListener("touchstart", stopAutoplay, { passive: true });
  root.addEventListener("focusin", stopAutoplay);

  root.addEventListener("mouseenter", () => { if (canHover.matches) startAutoplay(); });
  root.addEventListener("mouseleave", () => { if (canHover.matches) stopAutoplay(); });

  addEventListener("scroll", onPageScroll, { passive: true });
  // The number of cards in view changes with the window width.
  addEventListener("resize", () => {
    if (carousel.hidden) return;
    goTo(Math.min(currentIndex(), lastIndex()));
  });
}

export function syncReviewCarousel() {
  if (!carousel || carousel.hidden) return;
  stopAutoplay();
  carousel.dataset.index = 0;
  listOf().scrollLeft = 0;
  syncIndicators();
}
