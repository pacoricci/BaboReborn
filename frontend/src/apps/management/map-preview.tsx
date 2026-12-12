import { createEffect, createSignal, onCleanup, Show } from 'solid-js';
import { currentContent, loadMap } from '../../content/runtime';
import { themeByID } from '../../content/types';
import type { ArenaMap } from '../../maps/types';
import type { MapPreviewRenderer } from '../../presentation/scene/map-preview';

// Keep validated geometry across search, polling and the room summary. Only the large
// preview loads Babylon, and closing the room editor releases its WebGL context.
export function createMapPreviews() {
  const maps = new Map<string, Promise<ArenaMap>>();
  let renderer: MapPreviewRenderer | undefined;
  onCleanup(() => renderer?.dispose());
  return {
    load(id: string) {
      const info = currentContent().maps.find((map) => map.id === id);
      if (!info) throw new Error('Map unavailable');
      let pending = maps.get(id);
      if (!pending) {
        pending = loadMap(info).catch((error: unknown) => {
          maps.delete(id);
          throw error;
        });
        maps.set(id, pending);
      }
      return pending;
    },
    async render(map: ArenaMap, ctf: boolean, canvas: HTMLCanvasElement, signal: AbortSignal) {
      const { MapPreviewRenderer } = await import('../../presentation/scene/map-preview');
      if (signal.aborted) return;
      renderer ??= new MapPreviewRenderer();
      await renderer.draw(map, ctf, canvas, signal);
    },
  };
}

export type MapPreviews = ReturnType<typeof createMapPreviews>;

// The same small plan doubles as a fallback for devices without WebGL 2.
function drawPlan(canvas: HTMLCanvasElement, map: ArenaMap, ctf: boolean, sizePx: number) {
  const theme = themeByID(currentContent(), map.theme);
  const scale = Math.ceil(sizePx / Math.max(map.width, map.height));
  canvas.width = map.width * scale;
  canvas.height = map.height * scale;
  const context = canvas.getContext('2d')!;
  context.scale(scale, scale);
  context.fillStyle = theme.planFloor;
  context.fillRect(0, 0, map.width, map.height);
  for (const wall of map.walls) {
    const material = theme.materials[wall.material ?? theme.defaultMaterial]!;
    context.fillStyle = `hsl(${material.wallHue} 18% ${Math.min(78, 46 + (wall.height ?? 0.7) * 7)}%)`;
    context.fillRect(wall.x, map.height - wall.y - wall.h, wall.w, wall.h);
  }
  if (ctf && map.teams) {
    for (const team of ['blue', 'red'] as const) {
      const { x, y } = map.teams[team].base;
      context.fillStyle = team === 'blue' ? '#62baff' : '#ff775c';
      context.beginPath();
      context.arc(x, map.height - y, 0.85, 0, Math.PI * 2);
      context.fill();
    }
  }
}

export function MapPreview(props: {
  previews: MapPreviews;
  id: string;
  name: string;
  ctf: boolean;
  thumbnail?: boolean;
}) {
  let canvas!: HTMLCanvasElement;
  const [size, setSize] = createSignal('');
  const [status, setStatus] = createSignal('');
  createEffect(() => {
    const id = props.id;
    const ctf = props.ctf;
    const controller = new AbortController();
    const { signal } = controller;
    onCleanup(() => controller.abort());
    setSize('');
    setStatus('Loading map…');
    async function show() {
      const arena = await props.previews.load(id);
      if (signal.aborted) return;
      drawPlan(canvas, arena, ctf, props.thumbnail ? 96 : 256);
      setSize(`${arena.width} × ${arena.height}`);
      if (props.thumbnail) return;
      await props.previews.render(arena, ctf, canvas, signal);
      if (!signal.aborted) setStatus('');
    }
    const load = () =>
      void show().catch(() => {
        if (!signal.aborted) setStatus(size() ? 'Layout only' : 'Preview unavailable');
      });
    if (!props.thumbnail) return load();
    // Community catalogs can have hundreds of entries. Fetch just the visible rows.
    const observer = new IntersectionObserver(([entry]) => {
      if (!entry?.isIntersecting) return;
      observer.disconnect();
      load();
    });
    observer.observe(canvas.parentElement!);
    onCleanup(() => observer.disconnect());
  });
  return (
    <span class={props.thumbnail ? 'map-thumbnail' : 'map-preview'} aria-hidden={props.thumbnail}>
      <canvas
        ref={(element) => {
          canvas = element;
        }}
        role="img"
        aria-label={`Overhead view of ${props.name}`}
        hidden={!size()}
      />
      <Show when={!props.thumbnail}>
        <Show when={status()}>
          <span class="map-status" role="status">
            {status()}
          </span>
        </Show>
        <Show when={size()}>
          <span class="map-size">{size()}</span>
        </Show>
      </Show>
    </span>
  );
}
