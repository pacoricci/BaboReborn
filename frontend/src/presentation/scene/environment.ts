import { Engine } from '@babylonjs/core/Engines/engine';
import { Scene } from '@babylonjs/core/scene';
import { HemisphericLight } from '@babylonjs/core/Lights/hemisphericLight';
import { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import { ShadowGenerator } from '@babylonjs/core/Lights/Shadows/shadowGenerator';
import '@babylonjs/core/Lights/Shadows/shadowGeneratorSceneComponent';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Color3, Color4 } from '@babylonjs/core/Maths/math.color';
import { themeByID } from '../../content/types';
import type { Theme } from '../../content/types';
import type { ArenaMap } from '../../maps/types';
import type { VisualKit } from '../assets/visual-kit';
import { FloorDecals } from '../environment/floor-decals';
import { terrain } from '../environment/terrain';
import type { TerrainArt } from '../environment/terrain';

export function createArenaEngine(canvas: HTMLCanvasElement): Engine {
  const engine = new Engine(
    canvas,
    true,
    { stencil: false, preserveDrawingBuffer: false, disableWebGL2Support: false },
    false,
  );
  if (engine.webGLVersion !== 2) {
    engine.dispose();
    throw new Error('WebGL 2 is required. Enable graphics acceleration in Chrome and reload.');
  }
  return engine;
}

// The match and room editor share static art, lighting and shadow settings.
export function createArenaScene(engine: Engine, arena: ArenaMap, scenario: Theme) {
  const scene = new Scene(engine);
  scene.clearColor = Color4.FromHexString(`${scenario.background}ff`);
  scene.skipPointerMovePicking = true;
  scene.skipPointerDownPicking = true;
  scene.skipPointerUpPicking = true;
  const ambient = new HemisphericLight('sky', new Vector3(0, 1, 0), scene);
  ambient.intensity = 0.65;
  ambient.groundColor = Color3.FromHexString(scenario.groundLight);
  const sunlight = new DirectionalLight('sun', new Vector3(-0.5, -1, 0.7), scene);
  sunlight.intensity = 0.75;
  sunlight.position.set(arena.width / 2, 24, arena.height / 2);
  sunlight.shadowMinZ = 1;
  sunlight.shadowMaxZ = 80;
  const shadows = new ShadowGenerator(1024, sunlight);
  shadows.usePercentageCloserFiltering = true;
  shadows.filteringQuality = ShadowGenerator.QUALITY_LOW;
  shadows.bias = 0.002;
  shadows.normalBias = 0.015;
  shadows.setDarkness(0.22);
  return { scene, shadows };
}

export function buildTerrain(scene: Scene, arena: ArenaMap, kit: VisualKit, art?: TerrainArt) {
  terrain(
    scene,
    arena.width,
    { terrain: kit.terrain, earth: kit.earth, theme: themeByID(kit.content, arena.theme) },
    art,
    arena.height,
    arena.walls,
  );
}

export function buildArena(scene: Scene, arena: ArenaMap, kit: VisualKit, art?: TerrainArt) {
  buildTerrain(scene, arena, kit, art);
  for (const [id, wall] of arena.walls.entries()) kit.wall(wall, id);
  return new FloorDecals(scene, arena, kit.content, kit.status);
}
