import { FreeCamera } from '@babylonjs/core/Cameras/freeCamera';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { currentContent } from '../../content/runtime';
import { themeByID } from '../../content/types';
import type { ArenaMap } from '../../maps/types';
import { VisualKit } from '../assets/visual-kit';
import { loadTerrainArt } from '../environment/terrain-layout';
import { buildArena, createArenaEngine, createArenaScene } from './environment';

const PREVIEW_SIZE_PX = 1024;
const MAX_SNAPSHOTS = 3;
const PREVIEW_TIMEOUT_MS = 8000;

// One offscreen context per editor. Only the selected arena needs a scene, for one frame.
export class MapPreviewRenderer {
  private canvas = document.createElement('canvas');
  private engine = createArenaEngine(this.canvas);
  private snapshots = new Map<string, ImageBitmap>();
  private closed = false;

  async draw(arena: ArenaMap, ctf: boolean, output: HTMLCanvasElement, signal: AbortSignal) {
    const key = `${arena.id}:${ctf}`;
    let image = this.snapshots.get(key);
    if (!image) {
      image = await this.capture(arena, ctf, signal);
      if (!image || signal.aborted) {
        image?.close();
        return;
      }
      if (this.snapshots.size >= MAX_SNAPSHOTS) {
        const [oldest, bitmap] = this.snapshots.entries().next().value!;
        this.snapshots.delete(oldest);
        bitmap.close();
      }
      this.snapshots.set(key, image);
    }
    output.width = image.width;
    output.height = image.height;
    output.getContext('2d')!.drawImage(image, 0, 0);
  }

  private async capture(arena: ArenaMap, ctf: boolean, signal: AbortSignal) {
    const content = currentContent();
    const theme = themeByID(content, arena.theme);
    const art = theme.outdoorWear ? await loadTerrainArt(arena).catch(() => undefined) : undefined;
    if (signal.aborted) return;
    const { width, height } = arena;
    const span = Math.max(width, height);
    const scale = PREVIEW_SIZE_PX / span;
    this.engine.setSize(Math.round(width * scale), Math.round(height * scale));
    const { scene, shadows } = createArenaScene(this.engine, arena, theme);
    try {
      // Fit even the highest wall tops into the frame, looking down the same axis as a match.
      const tallest = Math.max(0, ...arena.walls.map((wall) => wall.height ?? 0.7));
      const distance = span * 1.5;
      const camera = new FreeCamera(
        'preview',
        new Vector3(width / 2, distance + tallest, height / 2),
        scene,
      );
      camera.upVector = new Vector3(0, 0, 1);
      camera.fov = 2 * Math.atan(height / (2 * distance));
      camera.setTarget(new Vector3(width / 2, 0, height / 2));
      camera.inputs.clear();
      const teams = ctf && arena.teams;
      const models = teams ? ['wall', 'base-blue', 'base-red', 'flag-blue', 'flag-red'] : ['wall'];
      const kit = new VisualKit(
        scene,
        (mesh) => shadows.addShadowCaster(mesh),
        arena.theme,
        content,
        models,
      );
      buildArena(scene, arena, kit, art);
      if (teams) {
        for (const team of ['blue', 'red'] as const) {
          const base = teams[team].base;
          for (const kind of ['base', 'flag'])
            kit.models.create(`${kind}-${team}`, null).position.set(base.x, 0.08, base.y);
        }
      }
      // Check readiness on frames instead of Babylon's 100 ms timer. During rapid
      // selection, finish pending shader compilation before releasing its program.
      const deadline = performance.now() + PREVIEW_TIMEOUT_MS;
      while (true) {
        if (performance.now() > deadline) throw new Error('Map preview timed out');
        if (signal.aborted || this.closed) {
          if (this.engine.areAllEffectsReady()) return;
        } else if (!Object.values(kit.status).includes('loading') && scene.isReady()) break;
        await new Promise(requestAnimationFrame);
        scene.incrementRenderId();
      }
      if (kit.contentFailure) throw new Error('Map textures unavailable');
      scene.render();
      return await createImageBitmap(this.canvas);
    } finally {
      scene.dispose();
      if (this.closed && !this.engine.scenes.length) this.engine.dispose();
    }
  }

  dispose() {
    this.closed = true;
    for (const bitmap of this.snapshots.values()) bitmap.close();
    this.snapshots.clear();
    if (!this.engine.scenes.length) this.engine.dispose();
  }
}
