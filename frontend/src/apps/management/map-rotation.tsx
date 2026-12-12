import { createMemo, createSignal, For, Index, Show } from 'solid-js';
import type { ManagedRoomDirectory } from '../../contracts/server';
import { MapPreview } from './map-preview';
import type { MapPreviews } from './map-preview';
import { MAX_ROTATION_MAPS } from './rules';
import './map-rotation.css';

const icons = {
  add: 'M12 5v14M5 12h14',
  included: 'm4 12 5 5L20 6',
  up: 'm5 15 7-7 7 7',
  down: 'm5 9 7 7 7-7',
  remove: 'M6 6l12 12M6 18 18 6',
  drag: 'M9 6h.1M15 6h.1M9 12h.1M15 12h.1M9 18h.1M15 18h.1',
  search: 'M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0Zm-2 5 6 6',
};

function Icon(props: { name: keyof typeof icons }) {
  return (
    <svg
      aria-hidden="true"
      width="20"
      height="20"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width={props.name === 'drag' ? 3 : 2}
      stroke-linecap="round"
      stroke-linejoin="round"
    >
      <path d={icons[props.name]} />
    </svg>
  );
}

export function MapRotation(props: {
  maps: ManagedRoomDirectory['maps'];
  name(id: string): string;
  previews: MapPreviews;
  rotation: string[];
  ctf: boolean;
  disabled: boolean;
  change(rotation: string[]): void;
}) {
  const [panel, setPanel] = createSignal<'catalog' | 'rotation'>('catalog');
  const [selected, setSelected] = createSignal(props.rotation[0]);
  const [query, setQuery] = createSignal('');
  const [dragging, setDragging] = createSignal<number | null>(null);
  const [target, setTarget] = createSignal<number | null>(null);
  const [announcement, setAnnouncement] = createSignal('');
  let order!: HTMLOListElement;
  let catalog!: HTMLUListElement;
  const full = () => props.rotation.length >= MAX_ROTATION_MAPS;
  const compatible = (id: string) => props.maps.some((map) => map.id === id);
  const matches = createMemo(() => {
    const term = query().trim().toLowerCase();
    return props.maps.filter((map) => map.name.toLowerCase().includes(term));
  });
  const preview = createMemo(
    () => props.maps.find((map) => map.id === selected()) ?? props.maps[0],
  );
  const remaining = createMemo(() => props.maps.filter((map) => !props.rotation.includes(map.id)));
  const count = () => `${props.rotation.length}/${MAX_ROTATION_MAPS}`;

  function update(rotation: string[], message: string) {
    if (props.disabled) return;
    props.change(rotation);
    setAnnouncement(message);
  }
  function add(id: string) {
    if (full() || props.disabled) return;
    setSelected(id);
    const rotation = [...props.rotation, id];
    update(rotation, `${props.name(id)} added at position ${rotation.length}.`);
    order.scrollTop = order.scrollHeight;
  }
  function remove(index: number) {
    const id = props.rotation[index]!;
    update(
      props.rotation.filter((_, i) => i !== index),
      `${props.name(id)} removed from position ${index + 1}.`,
    );
  }
  function showInCatalog(id: string) {
    if (!compatible(id)) return;
    setQuery('');
    setSelected(id);
    catalog.querySelector('.selected')?.scrollIntoView({ block: 'nearest' });
  }
  function move(from: number, to: number) {
    if (
      props.disabled ||
      from === to ||
      from < 0 ||
      to < 0 ||
      from >= props.rotation.length ||
      to >= props.rotation.length
    )
      return;
    const rotation = [...props.rotation];
    const [id] = rotation.splice(from, 1);
    rotation.splice(to, 0, id!);
    update(rotation, `${props.name(id!)} moved to position ${to + 1}.`);
    document.getElementById(`rotation-position-${to}`)?.focus();
  }
  function endDrag() {
    setDragging(null);
    setTarget(null);
  }

  return (
    <fieldset disabled={props.disabled} class="map-picker" data-panel={panel()}>
      <nav class="map-picker-tabs" aria-label="Map selection views">
        <button
          type="button"
          aria-pressed={panel() === 'catalog'}
          onClick={() => setPanel('catalog')}
        >
          Maps
        </button>
        <button
          type="button"
          aria-pressed={panel() === 'rotation'}
          onClick={() => setPanel('rotation')}
        >
          Rotation {count()}
        </button>
      </nav>
      <section class="map-catalog" aria-label="Map catalog">
        <div class="map-search">
          <Icon name="search" />
          <input
            type="search"
            aria-label="Search maps"
            placeholder="Search maps"
            value={query()}
            onInput={(event) => {
              setQuery(event.currentTarget.value);
              catalog.scrollTop = 0;
              if (matches().length && !matches().some((map) => map.id === selected()))
                setSelected(matches()[0]!.id);
            }}
            onKeyDown={(event) => {
              if (event.key === 'Enter' || event.key === 'ArrowDown') {
                event.preventDefault();
                catalog.querySelector('button')?.focus();
              }
            }}
          />
        </div>
        <ul
          ref={(element) => {
            catalog = element;
          }}
        >
          <For
            each={matches()}
            fallback={
              <li class="muted">
                {props.maps.length ? 'No matching maps.' : 'No maps for this mode.'}
              </li>
            }
          >
            {(map) => {
              const last = () => props.rotation.lastIndexOf(map.id);
              const included = () => last() >= 0;
              const copies = () => props.rotation.filter((id) => id === map.id).length;
              return (
                <li classList={{ selected: preview()?.id === map.id }}>
                  <button
                    type="button"
                    class="map-choice"
                    aria-label={`Preview ${map.name}`}
                    aria-pressed={preview()?.id === map.id}
                    onClick={() => setSelected(map.id)}
                    onKeyDown={(event) => {
                      if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
                      event.preventDefault();
                      const row = event.currentTarget.parentElement!;
                      const next =
                        event.key === 'ArrowUp'
                          ? row.previousElementSibling
                          : row.nextElementSibling;
                      const button = next?.querySelector('button');
                      button?.focus();
                      button?.click();
                    }}
                  >
                    <MapPreview
                      previews={props.previews}
                      id={map.id}
                      name={map.name}
                      ctf={props.ctf}
                      thumbnail
                    />
                    <span>{map.name}</span>
                  </button>
                  <button
                    type="button"
                    class="map-toggle"
                    aria-label={
                      included()
                        ? `Remove ${map.name} from rotation`
                        : `Add ${map.name} to rotation`
                    }
                    title={included() ? `Remove from position ${last() + 1}` : 'Add to rotation'}
                    classList={{ included: included() }}
                    disabled={!included() && full()}
                    onClick={() => (included() ? remove(last()) : add(map.id))}
                  >
                    <Show
                      when={copies() > 1}
                      fallback={<Icon name={included() ? 'included' : 'add'} />}
                    >
                      ×{copies()}
                    </Show>
                  </button>
                </li>
              );
            }}
          </For>
        </ul>
      </section>

      <section class="map-inspector" aria-label="Map preview">
        <Show when={preview()}>
          {(map) => (
            <>
              <MapPreview
                previews={props.previews}
                id={map().id}
                name={map().name}
                ctf={props.ctf}
              />
              <div class="preview-actions">
                <h3 title={map().name}>{map().name}</h3>
                <button
                  type="button"
                  title={`Replace rotation with ${map().name}`}
                  disabled={props.rotation.length === 1 && props.rotation[0] === map().id}
                  onClick={() => update([map().id], `Only ${map().name} in rotation.`)}
                >
                  Only this map
                </button>
                <button type="button" disabled={full()} onClick={() => add(map().id)}>
                  <Show when={!full()} fallback="Rotation full">
                    <Icon name="add" />
                    {props.rotation.includes(map().id) ? 'Add again' : 'Add to rotation'}
                  </Show>
                </button>
              </div>
            </>
          )}
        </Show>
      </section>

      <section class="rotation-editor" aria-label="Selected rotation">
        <header>
          <h3>
            Rotation <small>{count()}</small>
          </h3>
          <button
            type="button"
            disabled={full() || !remaining().length}
            title="Add remaining maps in catalog order, up to the limit"
            onClick={() => {
              const rotation = [...props.rotation, ...remaining().map((map) => map.id)].slice(
                0,
                MAX_ROTATION_MAPS,
              );
              update(rotation, `${rotation.length} maps in rotation.`);
            }}
          >
            Fill
          </button>
          <button
            type="button"
            disabled={!props.rotation.length}
            onClick={() => update([], 'Rotation cleared.')}
          >
            Clear
          </button>
        </header>
        <ol
          ref={(element) => {
            order = element;
          }}
        >
          <Index each={props.rotation} fallback={<li class="muted">Use + to add a map.</li>}>
            {(id, index) => (
              <li
                classList={{
                  'is-dragging': dragging() === index,
                  'drop-before': target() === index && dragging()! > index,
                  'drop-after': target() === index && dragging()! < index,
                }}
                onDragOver={(event) => {
                  if (dragging() === null || props.disabled) return;
                  event.preventDefault();
                  setTarget(index);
                }}
                onDrop={(event) => {
                  event.preventDefault();
                  const from = dragging();
                  endDrag();
                  if (from !== null) move(from, index);
                }}
              >
                <button
                  type="button"
                  class="rotation-position"
                  id={`rotation-position-${index}`}
                  draggable={!props.disabled}
                  aria-label={`${props.name(id())}, position ${index + 1}. Use Alt and arrow keys to reorder.`}
                  title="Preview or drag to reorder"
                  onClick={() => showInCatalog(id())}
                  onDragStart={(event) => {
                    setDragging(index);
                    if (event.dataTransfer) {
                      event.dataTransfer.effectAllowed = 'move';
                      event.dataTransfer.setData('text/plain', String(index));
                    }
                  }}
                  onDragEnd={endDrag}
                  onKeyDown={(event) => {
                    if (event.altKey && (event.key === 'ArrowUp' || event.key === 'ArrowDown')) {
                      event.preventDefault();
                      move(index, index + (event.key === 'ArrowUp' ? -1 : 1));
                    }
                  }}
                >
                  <Icon name="drag" />
                  <span class="position-number">{index + 1}</span>
                  <span>
                    {props.name(id())}
                    <Show when={!compatible(id())}>
                      <small class="error">Not compatible with this mode</small>
                    </Show>
                  </span>
                </button>
                <button
                  type="button"
                  disabled={index === 0}
                  aria-label={`Move ${props.name(id())} up`}
                  onClick={() => move(index, index - 1)}
                >
                  <Icon name="up" />
                </button>
                <button
                  type="button"
                  disabled={index === props.rotation.length - 1}
                  aria-label={`Move ${props.name(id())} down`}
                  onClick={() => move(index, index + 1)}
                >
                  <Icon name="down" />
                </button>
                <button
                  type="button"
                  class="remove-map"
                  aria-label={`Remove ${props.name(id())}`}
                  onClick={() => {
                    remove(index);
                    const next = Math.min(index, props.rotation.length - 1);
                    if (next >= 0) document.getElementById(`rotation-position-${next}`)?.focus();
                    else setPanel('catalog');
                  }}
                >
                  <Icon name="remove" />
                </button>
              </li>
            )}
          </Index>
        </ol>
      </section>
      <span class="visually-hidden" role="status">
        {announcement()}
      </span>
    </fieldset>
  );
}
