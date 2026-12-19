import { createEffect, createSignal, For, on, Show } from 'solid-js';
import { EQUIPMENT_NAMES, PRIMARIES, SECONDARIES, isPrimary } from '../../core/equipment';
import type { Primary, Secondary } from '../../core/equipment';
import { settingsSections } from '../../player/game-options';
import type { SettingsSection } from '../../player/game-options';
import { equipmentHelp } from '../../player/equipment-help';
import { SettingsPanel } from '../../player/settings-view';
import type { PlayerSettings } from '../../player/player-preferences';

export function Loadout(props: {
  settings: PlayerSettings;
  select: (primary: Primary, secondary: Secondary) => void;
}) {
  // Opening under a stationary cursor must not replace the selected weapon's hint.
  let focused: Primary | Secondary = props.settings.primary;
  const [preview, setPreview] = createSignal<Primary | Secondary>(focused);
  const hint = (item: Primary | Secondary) => equipmentHelp(item, props.settings.bindings);
  function group(slot: 'primary' | 'secondary', items: readonly (Primary | Secondary)[]) {
    return (
      <fieldset class="equipment-picker">
        <legend>{slot === 'primary' ? 'Primary' : 'Secondary'}</legend>
        <div class="equipment-grid">
          <For each={items}>
            {(item) => (
              <label
                class="equipment-option"
                data-preview={preview() === item ? '' : undefined}
                onPointerMove={() => setPreview(item)}
                onPointerLeave={() => setPreview(focused)}
              >
                <input
                  type="radio"
                  name={slot}
                  value={item}
                  checked={props.settings[slot] === item}
                  aria-description={hint(item)}
                  onFocus={() => {
                    focused = item;
                    setPreview(item);
                  }}
                  onChange={() => {
                    if (isPrimary(item)) props.select(item, props.settings.secondary);
                    else props.select(props.settings.primary, item);
                  }}
                />
                <img src={`/equipment/${item}.png`} alt="" width="160" height="120" />
                <span>{EQUIPMENT_NAMES[item]}</span>
              </label>
            )}
          </For>
        </div>
      </fieldset>
    );
  }
  return (
    <>
      <div class="menu-scroll">
        {group('primary', PRIMARIES)}
        {group('secondary', SECONDARIES)}
      </div>
      <p class="equipment-hint">
        <strong>{EQUIPMENT_NAMES[preview()]}</strong> {hint(preview())}
      </p>
    </>
  );
}

const sections = Object.keys(settingsSections) as SettingsSection[];

export function MatchSettings(props: {
  section: SettingsSection;
  navigate: (section: SettingsSection) => void;
  settings: PlayerSettings;
  change: (patch: Partial<PlayerSettings>) => void;
  diagnostics: () => void;
  diagnosticsNotice: string;
}) {
  let content!: HTMLDivElement;
  function switchTab(event: KeyboardEvent, index: number) {
    const next = {
      ArrowRight: (index + 1) % sections.length,
      ArrowLeft: (index + sections.length - 1) % sections.length,
      Home: 0,
      End: sections.length - 1,
    }[event.key];
    if (next === undefined) return;
    event.preventDefault();
    props.navigate(sections[next]!);
    document.getElementById(`tab-${sections[next]}`)?.focus();
  }
  createEffect(
    on(
      () => props.section,
      () => {
        content.scrollTop = 0;
      },
    ),
  );
  createEffect(() => {
    if (props.section === 'graphics' && props.diagnosticsNotice) {
      const details = content.querySelector('details')!;
      details.open = true;
      details.querySelector('summary')?.focus();
      details.scrollIntoView({ block: 'nearest' });
    }
  });
  return (
    <>
      <div class="settings-tabs" role="tablist" aria-label="Settings">
        <For each={sections}>
          {(section, index) => (
            <button
              role="tab"
              id={`tab-${section}`}
              aria-selected={props.section === section}
              aria-controls="settings-content"
              tabindex={props.section === section ? 0 : -1}
              onClick={() => props.navigate(section)}
              onKeyDown={(event) => switchTab(event, index())}
            >
              {settingsSections[section]}
            </button>
          )}
        </For>
      </div>
      <div
        ref={(element) => {
          content = element;
        }}
        id="settings-content"
        class="menu-scroll"
        role="tabpanel"
        aria-labelledby={`tab-${props.section}`}
      >
        <SettingsPanel
          settings={props.settings}
          section={props.section}
          change={props.change}
          diagnostics={
            <>
              <button class="text-action" aria-keyshortcuts="L F8" onClick={props.diagnostics}>
                Export diagnostics · L
              </button>
              <Show when={props.diagnosticsNotice}>
                <p class="muted" role="status">
                  {props.diagnosticsNotice}
                </p>
              </Show>
            </>
          }
        />
      </div>
    </>
  );
}
