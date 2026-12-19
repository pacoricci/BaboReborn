import { Nickname } from '../../ui/nickname';
import { isMenuShortcut } from './menu-shortcut';
import { Loadout, MatchSettings } from './menu-panels';
import { actionLabels, bindingLabel } from '../../player/game-options';
import type { Action } from '../../player/game-options';
import type { PlayerSettings } from '../../player/player-preferences';
import { createEffect, createSignal, For, on, onCleanup, Show } from 'solid-js';
import { render } from 'solid-js/web';
import { EQUIPMENT_NAMES } from '../../core/equipment';
import type { Primary, Secondary } from '../../core/equipment';
import { equipmentHelp } from '../../player/equipment-help';
import type { MatchScreen, MatchPanel } from './screen';

interface MatchScreenCommands {
  help: () => void;
  diagnostics: () => void;
  join: () => void;
  arena: () => void;
  leave: () => void;
  rooms: string;
  panel: (panel: MatchPanel) => void;
  retry: () => void;
  select: (primary: Primary, secondary: Secondary) => void;
  options: (patch: Partial<PlayerSettings>) => void;
  copy: (link: string) => Promise<void>;
}
function RankingTable(props: { rows: MatchScreen['state']['results']['rows'] }) {
  return (
    <table>
      <thead>
        <tr>
          <For each={['#', 'Player', 'Score', 'Kills', 'Deaths']}>
            {(heading) => <th scope="col">{heading}</th>}
          </For>
        </tr>
      </thead>
      <tbody>
        <For each={props.rows}>
          {(row) => (
            <tr data-own={row.own ? '' : undefined}>
              <td>{row.place}</td>
              <th scope="row">
                <Nickname text={row.name} colors={row.nicknameColors} />
              </th>
              <td>{row.score}</td>
              <td>{row.kills}</td>
              <td>{row.deaths}</td>
            </tr>
          )}
        </For>
        <Show when={!props.rows.length}>
          <tr>
            <td colSpan={5} class="score-empty">
              No players yet
            </td>
          </tr>
        </Show>
      </tbody>
    </table>
  );
}

export function mountMatchScreen(
  host: HTMLElement,
  screen: MatchScreen,
  commands: MatchScreenCommands,
) {
  const dispose = render(() => {
    const state = screen.state;
    const [copyStatus, setCopyStatus] = createSignal('');
    const [copyFallback, setCopyFallback] = createSignal(false);
    const [fullscreen, setFullscreen] = createSignal(!!document.fullscreenElement);
    const [fullscreenPending, setFullscreenPending] = createSignal(false);
    const [fullscreenError, setFullscreenError] = createSignal('');
    const syncFullscreen = () => setFullscreen(!!document.fullscreenElement);
    document.addEventListener('fullscreenchange', syncFullscreen);
    onCleanup(() => document.removeEventListener('fullscreenchange', syncFullscreen));
    const fullscreenShortcut = (event: KeyboardEvent) => {
      if (
        event.code !== 'KeyG' ||
        event.defaultPrevented ||
        event.ctrlKey ||
        event.metaKey ||
        event.altKey ||
        !document.fullscreenEnabled ||
        (event.target instanceof Element &&
          event.target.closest('input, textarea, select, [contenteditable]'))
      )
        return;
      event.preventDefault();
      if (!event.repeat) void toggleFullscreen();
    };
    window.addEventListener('keydown', fullscreenShortcut);
    onCleanup(() => window.removeEventListener('keydown', fullscreenShortcut));
    const diagnosticsShortcut = (event: KeyboardEvent) => {
      if (
        (event.code !== 'KeyL' && event.code !== 'F8') ||
        event.defaultPrevented ||
        event.ctrlKey ||
        event.metaKey ||
        event.altKey ||
        event.shiftKey ||
        (event.target instanceof Element &&
          event.target.closest('input, textarea, select, [contenteditable]'))
      )
        return;
      event.preventDefault();
      if (!event.repeat) commands.diagnostics();
    };
    window.addEventListener('keydown', diagnosticsShortcut);
    onCleanup(() => window.removeEventListener('keydown', diagnosticsShortcut));
    let disposed = false;
    let menu!: HTMLElement;
    let help!: HTMLDialogElement;
    const [info, setInfo] = createSignal(false);
    const panel = () => (state.open && state.ready ? state.panel : 'match');
    const settingsSection = () => {
      const current = panel();
      return current === 'match' || current === 'loadout' ? null : current;
    };
    const selection = () =>
      `${EQUIPMENT_NAMES[state.settings.primary]} / ${EQUIPMENT_NAMES[state.settings.secondary]}`;
    let invite!: HTMLInputElement;
    let wasOpen = false;
    let previousPanel = 'match';
    onCleanup(() => {
      disposed = true;
    });
    // Clicking the arena around the menu returns to it like Esc. Press and release must both
    // land outside, so drags from sliders or selected text never dismiss the menu.
    let pressedOutside = false;
    const outside = (event: PointerEvent) =>
      event.button === 0 &&
      state.open &&
      !state.help &&
      event.target instanceof Node &&
      !menu.contains(event.target);
    const pressOutside = (event: PointerEvent) => {
      pressedOutside = outside(event);
    };
    const releaseOutside = (event: PointerEvent) => {
      if (pressedOutside && outside(event)) commands.arena();
      pressedOutside = false;
    };
    window.addEventListener('pointerdown', pressOutside);
    window.addEventListener('pointerup', releaseOutside);
    onCleanup(() => {
      window.removeEventListener('pointerdown', pressOutside);
      window.removeEventListener('pointerup', releaseOutside);
    });
    createEffect(
      on(
        () => [
          state.open,
          state.help,
          panel(),
          state.ready,
          state.canJoin,
          state.joining,
          state.intermission,
          state.failed,
        ],
        () => {
          if (state.help && !help.open) help.showModal();
          else if (!state.help && help.open) help.close();
          const current = panel();
          if (!state.open) {
            setInfo(false);
            setCopyStatus('');
            setCopyFallback(false);
          } else if (!state.help) {
            // Moving between settings tabs leaves focus on the active tab.
            if (current !== previousPanel && current === 'loadout') {
              menu.querySelector<HTMLInputElement>('input:checked')?.focus();
            } else if (
              settingsSection() &&
              (previousPanel === 'match' || previousPanel === 'loadout')
            ) {
              menu.querySelector('h2')?.focus();
            } else if (current === 'match' && current !== previousPanel && state.ready) {
              const trigger = previousPanel === 'loadout' ? '#loadout-toggle' : '#settings-toggle';
              menu.querySelector<HTMLButtonElement>(trigger)?.focus();
            } else if (
              !wasOpen ||
              document.activeElement === document.body ||
              document.activeElement?.closest('[hidden], :disabled')
            ) {
              menu.scrollTop = 0;
              menu.focus();
            }
          }
          wasOpen = state.open;
          previousPanel = current;
        },
      ),
    );
    async function toggleFullscreen() {
      if (fullscreenPending()) return;
      setFullscreenPending(true);
      setFullscreenError('');
      try {
        if (document.fullscreenElement) await document.exitFullscreen();
        else await document.documentElement.requestFullscreen();
      } catch {
        if (!disposed) setFullscreenError('Full screen unavailable. Try again.');
      } finally {
        if (!disposed) setFullscreenPending(false);
      }
    }
    async function copy() {
      if (!state.invite) return;
      try {
        await commands.copy(state.invite);
        if (!disposed) setCopyStatus('Link copied.');
      } catch {
        if (disposed) return;
        setCopyFallback(true);
        setCopyStatus('Select and copy the room link.');
        invite.select();
      }
    }
    const action = (callback: () => void) => (event: MouseEvent) => {
      event.preventDefault();
      callback();
    };
    return (
      <>
        <Show
          when={state.respawnSeconds !== null && !state.open && !state.help && !state.showScores}
        >
          <div id="respawn-countdown" role="status" aria-live="polite" aria-atomic="true">
            <span class="respawn-label">Respawn</span>
            <Show
              when={state.respawnSeconds! > 0}
              fallback={
                <span class="respawn-ready">
                  {state.autoRespawn
                    ? 'Respawning…'
                    : `${bindingLabel(state.settings.bindings.fire)} to respawn`}
                </span>
              }
            >
              <strong class="respawn-seconds">{state.respawnSeconds}</strong>
            </Show>
          </div>
        </Show>
        <dialog
          ref={(element) => {
            help = element;
          }}
          id="controls-help"
          aria-labelledby="controls-title"
          onCancel={(event) => {
            event.preventDefault();
            commands.help();
          }}
          onKeyDown={(event) => {
            if (isMenuShortcut(event)) {
              event.preventDefault();
              event.stopPropagation();
              if (!event.repeat) commands.help();
            }
          }}
        >
          <header class="controls-heading">
            <h2 id="controls-title">Controls</h2>
            <button class="text-action" onClick={() => commands.help()}>
              Close <kbd>Esc</kbd>
            </button>
          </header>
          <dl class="match-controls">
            <For
              each={[
                ...Object.entries(actionLabels).map(([key, label]) => [
                  bindingLabel(state.settings.bindings[key as Action]),
                  label,
                ]),
                ['Mouse', 'Aim'],
                ['Arrow keys', 'Move'],
                ['Esc / M', 'Match menu'],
                ['H', 'Controls'],
                ['L / F8', 'Export diagnostics'],
                ['G', 'Toggle full screen'],
              ]}
            >
              {(control) => (
                <div>
                  <dt>{control[1]}</dt>
                  <dd>{control[0]}</dd>
                </div>
              )}
            </For>
          </dl>
          <p>
            {equipmentHelp(state.settings.primary, state.settings.bindings)}{' '}
            {equipmentHelp(state.settings.secondary, state.settings.bindings)}
          </p>
          <p class="muted">Each life includes 2 grenades and 1 Molotov.</p>
          <footer>
            <button class="text-action" onClick={() => commands.panel('controls')}>
              Edit bindings
            </button>
            <span>The match continues.</span>
          </footer>
        </dialog>
        <main
          ref={(element) => {
            menu = element;
          }}
          id="online-menu"
          class="online-menu"
          tabindex="-1"
          aria-labelledby="title"
          hidden={!state.open}
          data-state={state.status}
          data-panel={panel()}
        >
          <h1 id="title" class="sr-only">
            {state.title}
          </h1>
          <header class="menu-heading" hidden={panel() !== 'match'}>
            <p id="room-name">{state.room}</p>
            <p class="arena-summary">
              <span id="arena-name">{state.arena}</span>
              <span id="server-info">{state.serverInfo}</span>
            </p>
          </header>
          <Show when={panel() !== 'match'}>
            <header class="panel-heading">
              <h2 tabindex="-1">{panel() === 'loadout' ? 'Loadout' : 'Settings'}</h2>
              <button id="panel-back" class="text-action" onClick={() => commands.panel('match')}>
                Back
              </button>
            </header>
            <Show when={panel() === 'loadout'}>
              <Loadout settings={state.settings} select={commands.select} />
              <p class="spawn-summary">
                {state.spectator ? 'Selected' : 'Next spawn'} · {selection()}
              </p>
            </Show>
            <Show when={settingsSection()}>
              {(section) => (
                <MatchSettings
                  section={section()}
                  navigate={commands.panel}
                  settings={state.settings}
                  change={commands.options}
                  diagnostics={commands.diagnostics}
                  diagnosticsNotice={state.diagnosticsNotice}
                />
              )}
            </Show>
          </Show>
          <p id="preferences-status" role="status">
            {state.preferencesStatus}
          </p>
          <p id="connection" role="status" hidden={state.ready}>
            {state.connection}
          </p>
          <p id="notice" class="state-notice" role="status" hidden={state.hideNotice}>
            {state.notice}
          </p>
          <div class="menu-actions">
            <button
              id="join"
              hidden={!state.ready || !state.spectator || state.intermission}
              disabled={!state.canJoin}
              onClick={commands.join}
            >
              {state.joining ? 'Joining…' : 'Play'}
            </button>
            <button
              id="watch"
              hidden={!state.ready || !state.spectator || state.intermission}
              disabled={state.joining}
              onClick={commands.arena}
            >
              Spectate
            </button>
            <button
              id="resume"
              hidden={!state.ready || state.spectator || state.intermission}
              disabled={state.joining}
              onClick={commands.arena}
            >
              {state.returnLabel} <kbd aria-hidden="true">Esc</kbd>
            </button>
            <button
              id="view-results"
              hidden={!state.ready || !state.intermission}
              onClick={commands.arena}
            >
              View results
            </button>
            <button id="retry" hidden={!state.failed} onClick={commands.retry}>
              {state.hasSession ? 'Reconnect' : 'Retry connection'}
            </button>
          </div>
          <p
            id="reconnect-note"
            class="muted"
            hidden={!state.failed || !state.hasSession || !state.guest}
          >
            Reconnecting resets your score.
          </p>
          <div class="menu-home" hidden={panel() !== 'match'}>
            <div class="menu-choices" hidden={!state.ready}>
              <button
                id="loadout-toggle"
                aria-label="Loadout"
                class="menu-choice"
                aria-describedby="loadout-summary"
                onClick={() => commands.panel('loadout')}
              >
                <span>Loadout</span>
                <span id="loadout-summary">
                  <Show when={!state.spectator}>Next spawn · </Show>
                  {selection()}
                </span>
                <Show
                  when={
                    state.open &&
                    state.ready &&
                    (state.spectator || state.respawnSeconds !== null || state.intermission)
                  }
                >
                  <span class="loadout-images">
                    <img
                      src={`/equipment/${state.settings.primary}.png`}
                      alt=""
                      width="160"
                      height="120"
                    />
                    <img
                      src={`/equipment/${state.settings.secondary}.png`}
                      alt=""
                      width="160"
                      height="120"
                    />
                  </span>
                </Show>
              </button>
              <button
                id="settings-toggle"
                class="menu-choice"
                onClick={() => commands.panel('audio')}
              >
                Settings
              </button>
            </div>
            <div class="menu-tools">
              <button
                id="online-copy"
                class="text-action"
                aria-label="Copy invite link"
                hidden={!state.invite}
                onClick={() => void copy()}
              >
                Copy invite
              </button>
              <button
                class="text-action"
                id="fullscreen-toggle"
                hidden={!document.fullscreenEnabled}
                disabled={fullscreenPending()}
                aria-pressed={fullscreen()}
                aria-keyshortcuts="G"
                onClick={() => void toggleFullscreen()}
              >
                {fullscreen() ? 'Exit full screen' : 'Full screen'} <kbd>G</kbd>
              </button>
              <button
                class="text-action"
                id="controls-toggle"
                hidden={!state.ready}
                onClick={commands.help}
              >
                Controls <kbd>H</kbd>
              </button>
            </div>
            <input
              ref={(element) => {
                invite = element;
              }}
              id="online-invite"
              aria-label="Room link"
              readonly
              value={state.invite}
              hidden={!copyFallback()}
            />
            <p id="online-copy-status" role="status">
              {copyStatus()}
            </p>
            <footer class="menu-footer">
              <a href={commands.rooms} id="leave" onClick={action(commands.leave)}>
                {state.hasSession ? 'Leave room' : 'Back to rooms'}
              </a>
              <Show when={state.failed && state.portal}>
                <a id="all-servers" href={state.portal!}>
                  All rooms
                </a>
              </Show>
              <button
                class="text-action"
                aria-controls="menu-info"
                aria-expanded={info()}
                onClick={() => setInfo(!info())}
              >
                Info
              </button>
            </footer>
            <nav id="menu-info" aria-label="Information" hidden={!info()}>
              <a
                href="/privacy.html"
                target="_blank"
                rel="noopener"
                aria-label="Privacy & cookies (new tab)"
              >
                Privacy &amp; cookies
              </a>
              <a href="/terms.html" target="_blank" rel="noopener" aria-label="Terms (new tab)">
                Terms
              </a>
              <a href="/credits.html" target="_blank" rel="noopener" aria-label="Credits (new tab)">
                Credits
              </a>
            </nav>
          </div>
          <p class="muted" role="status" hidden={!fullscreenError()}>
            {fullscreenError()}
          </p>
        </main>
        <section
          id="standings"
          data-teams={state.results.teams ? '' : undefined}
          hidden={state.open || (!state.showScores && !state.results.intermission)}
          aria-label="Scoreboard"
        >
          <h2 id="round-title">{state.results.intermission ? 'Final scores' : 'Scoreboard'}</h2>
          <p id="result-summary">
            <Show when={state.results.winner} keyed fallback={state.results.summary}>
              {(winner) => (
                <>
                  <Nickname text={winner.nickname} colors={winner.nicknameColors} />
                  {state.results.summary.slice(winner.nickname.length)}
                </>
              )}
            </Show>
          </p>
          <div id="ranking">
            <Show when={state.results.teams} fallback={<RankingTable rows={state.results.rows} />}>
              <For each={state.results.teams}>
                {(team) => (
                  <section class="score-team" data-team={team.team} aria-label={team.label}>
                    <header class="score-team-heading">
                      <h3>{team.label}</h3>
                      <p>
                        <strong>{team.score}</strong> {team.unit}
                      </p>
                    </header>
                    <RankingTable
                      rows={state.results.rows.filter((row) => row.team === team.team)}
                    />
                  </section>
                )}
              </For>
            </Show>
          </div>
          <p id="round-status">{state.results.notice}</p>
          <div id="result-actions" class="result-actions" hidden={!state.results.intermission}>
            <button id="result-equipment" onClick={() => commands.panel('loadout')}>
              Next spawn equipment
            </button>
            <a href={commands.rooms} id="result-leave" onClick={action(() => commands.leave())}>
              Leave room →
            </a>
          </div>
        </section>
        <div role="status" class="room-operation-warning">
          {state.warning}
        </div>
      </>
    );
  }, host);
  return { dispose };
}
