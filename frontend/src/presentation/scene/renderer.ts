import { ArenaObjects } from '../environment/arena-objects';
import type { FloorDecals } from '../environment/floor-decals';
import { ArenaActors } from '../actors/arena-actors';
import { BloodEffects } from '../effects/blood';
import { ArenaEffects } from '../effects/arena-effects';
import { drawMinimap } from '../ui/minimap';
import { loadTerrainArt } from '../environment/terrain-layout';
import { themeByID } from '../../content/types';
import type { Catalog } from '../../content/types';
import { currentContent } from '../../content/runtime';
import type { TerrainArt } from '../environment/terrain';
// Babylon presentation consumes an arena and visual data, without practice lifecycle state.
import type { Engine } from '@babylonjs/core/Engines/engine';
import type { Scene } from '@babylonjs/core/scene';
import { FreeCamera } from '@babylonjs/core/Cameras/freeCamera';
import { buildArena, buildTerrain, createArenaEngine, createArenaScene } from './environment';
import { VisualKit } from '../assets/visual-kit';
import { Vector3, Matrix } from '@babylonjs/core/Maths/math.vector';
import '@babylonjs/core/Culling/ray';
import { CAMERA, followCamera } from '../camera';
import { clamp } from '../../core/geometry';
import type { Vec2, Vec3 } from '../../core/geometry';
import type { ArenaMap } from '../../maps/types';
import type { ArenaView, PlayerView, ShotView } from '../view';

export { createArenaEngine } from './environment';

export class ArenaRenderer {
  readonly engine: Engine;
  readonly scene: Scene;
  readonly camera: FreeCamera;
  readonly kit: VisualKit;
  readonly decals: FloorDecals | undefined;
  reducedEffects = false;
  private resolutionScale = 1;
  private bodies: ArenaActors;
  private effects: ArenaEffects;
  private bloodEffects: BloodEffects;
  private lastRenderedAt: number | undefined;
  private miniContext: CanvasRenderingContext2D;
  private cameraPosition: Vec2;
  private objects: ArenaObjects;

  constructor(
    private canvas: HTMLCanvasElement,
    minimap: HTMLCanvasElement,
    private arena: ArenaMap,
    view: ArenaView,
    terrainArt?: TerrainArt,
    engine?: Engine,
    content: Catalog = currentContent(),
    environment = true,
  ) {
    if (engine && engine.webGLVersion !== 2)
      throw new Error('WebGL 2 is required. Enable graphics acceleration in Chrome and reload.');
    this.engine = engine ?? createArenaEngine(canvas);
    const scenario = themeByID(content, arena.theme);
    const { scene, shadows } = createArenaScene(this.engine, arena, scenario);
    this.scene = scene;
    this.cameraPosition = { x: view.player.x, y: view.player.y };
    this.camera = new FreeCamera(
      'overhead',
      new Vector3(this.cameraPosition.x, CAMERA.height, this.cameraPosition.y),
      this.scene,
    );
    this.camera.upVector = new Vector3(0, 0, 1);
    this.camera.fov = CAMERA.verticalFovRadians;
    this.camera.minZ = CAMERA.near;
    this.camera.maxZ = CAMERA.far;
    this.camera.freezeProjectionMatrix(
      Matrix.PerspectiveFovLH(CAMERA.verticalFovRadians, CAMERA.aspect, CAMERA.near, CAMERA.far),
    );
    this.camera.setTarget(new Vector3(this.cameraPosition.x, 0, this.cameraPosition.y));
    this.camera.inputs.clear();
    this.kit = new VisualKit(
      this.scene,
      (mesh) => shadows.addShadowCaster(mesh),
      arena.theme,
      content,
    );
    this.objects = new ArenaObjects(this.scene, this.kit);
    this.decals = environment ? buildArena(scene, arena, this.kit, terrainArt) : undefined;
    if (environment && !terrainArt && scenario.outdoorWear) {
      this.kit.status['terrain-layouts.json'] = 'loading';
      void loadTerrainArt(arena)
        .then((art) => {
          if (this.scene.isDisposed) return;
          if (art) {
            this.scene.getMeshByName('floor')?.dispose();
            this.scene.getMeshByName('terrain-wear')?.dispose();
            buildTerrain(scene, arena, this.kit, art);
          }
          this.kit.status['terrain-layouts.json'] = 'ready';
        })
        .catch(() => {
          if (!this.scene.isDisposed) this.kit.status['terrain-layouts.json'] = 'failed';
        });
    }
    this.bodies = new ArenaActors(this.scene, this.kit, (mesh) => shadows.addShadowCaster(mesh));
    this.effects = new ArenaEffects(this.scene);
    this.bloodEffects = new BloodEffects(this.scene);
    this.miniContext = minimap.getContext('2d')!;
    this.resize();
    this.render(view, { x: view.player.x, y: view.player.y + 1 }, 0, false);
  }

  appearanceSnapshot() {
    return {
      ...this.bodies.snapshot(),
      devices: this.objects.snapshot(),
    };
  }

  resize(): void {
    // Cap actual pixels at 1080p, retaining the canvas aspect ratio.
    const scale = Math.min(1, 1920 / this.canvas.clientWidth, 1080 / this.canvas.clientHeight);
    this.engine.setSize(
      Math.round(this.canvas.clientWidth * scale * this.resolutionScale),
      Math.round(this.canvas.clientHeight * scale * this.resolutionScale),
    );
  }

  aim(clientX: number, clientY: number): Vec2 {
    const bounds = this.canvas.getBoundingClientRect();
    const ray = this.scene.createPickingRay(
      ((clientX - bounds.left) * this.engine.getRenderWidth()) / bounds.width,
      ((clientY - bounds.top) * this.engine.getRenderHeight()) / bounds.height,
      Matrix.Identity(),
      this.camera,
    );
    const distance = -ray.origin.y / ray.direction.y;
    return {
      x: clamp(ray.origin.x + ray.direction.x * distance, 0, this.arena.width),
      y: clamp(ray.origin.z + ray.direction.z * distance, 0, this.arena.height),
    };
  }

  shot(shot: ShotView, actorID?: number): void {
    this.bodies.shot(shot, actorID);
    this.effects.shot(shot);
  }

  blood(position: Vec2, damage: number): void {
    if (this.reducedEffects) return;
    this.bloodEffects.hit(position, damage);
  }

  clearBlood(): void {
    this.bloodEffects.reset();
  }

  explosion(position: Vec3, radius: number): void {
    this.effects.explosion(position, radius);
  }

  reset(player: Readonly<PlayerView>): void {
    this.bodies.reset();
    this.cameraPosition.x = player.x;
    this.cameraPosition.y = player.y;
    this.effects.reset();
    this.clearBlood();
  }

  setQuality(quality: 'low' | 'medium' | 'high'): void {
    this.resolutionScale = quality === 'low' ? 0.5 : quality === 'medium' ? 0.75 : 1;
    this.resize();
    this.scene.shadowsEnabled = quality !== 'low';
  }

  render(view: ArenaView, aim: Vec2, dt: number, playing: boolean): void {
    const now = performance.now();
    const rollDt = Math.max(
      dt,
      this.lastRenderedAt === undefined ? 0 : (now - this.lastRenderedAt) / 1000,
    );
    this.lastRenderedAt = now;
    const displayed = view.player;
    if (playing && !view.camera)
      followCamera(this.cameraPosition, displayed, aim, this.arena.width, dt, this.arena.height);
    if (view.camera) {
      this.cameraPosition.x += (view.camera.target.x - this.cameraPosition.x) * CAMERA.follow * dt;
      this.cameraPosition.y += (view.camera.target.y - this.cameraPosition.y) * CAMERA.follow * dt;
    }
    const targetHeight = view.camera?.height ?? CAMERA.height;
    const height =
      displayed.primary === 'sniper' && playing
        ? targetHeight
        : this.camera.position.y + (targetHeight - this.camera.position.y) * CAMERA.follow * dt;
    this.camera.position.set(this.cameraPosition.x, height, this.cameraPosition.y);
    this.camera.setTarget(new Vector3(this.cameraPosition.x, 0, this.cameraPosition.y));
    this.bodies.render(view, dt, rollDt);
    this.effects.render(dt);
    if (this.reducedEffects) this.clearBlood();
    else this.bloodEffects.render(dt);
    this.objects.render(view.objects ?? [], dt);
    this.scene.render();
  }

  minimap(view: ArenaView): void {
    drawMinimap(this.miniContext, this.arena, view, {
      ...this.cameraPosition,
      height: this.camera.position.y,
      fov: this.camera.fov,
    });
  }
}
