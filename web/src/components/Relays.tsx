import { createSignal, For, onSettled, Show } from "solid-js";
import type { Relay } from "../api";
import * as api from "../api";

export default function Relays() {
	const [relays, setRelays] = createSignal<Relay[]>([]);
	const [url, setUrl] = createSignal("");
	const [message, setMessage] = createSignal("");

	function report(work: () => Promise<void>) {
		work().catch((error: unknown) => setMessage(String(error)));
	}

	function save(target: string, enabled: boolean) {
		report(async () => {
			await api.saveRelay(target, enabled);
			setRelays(await api.listRelays());
		});
	}

	function add() {
		report(async () => {
			await api.saveRelay(url(), false);
			setUrl("");
			setRelays(await api.listRelays());
		});
	}

	function remove(target: string) {
		report(async () => {
			await api.deleteRelay(target);
			setRelays(await api.listRelays());
		});
	}

	onSettled(() => {
		report(async () => {
			setRelays(await api.listRelays());
		});
	});

	return (
		<section>
			<h2>Relay</h2>
			<table>
				<thead>
					<tr>
						<th>URL</th>
						<th>有効</th>
						<th />
					</tr>
				</thead>
				<tbody>
					<For each={relays()}>
						{(relay) => (
							<tr>
								<td>{relay.url}</td>
								<td>
									<input
										type="checkbox"
										checked={relay.enabled}
										onChange={(event) =>
											save(relay.url, event.currentTarget.checked)
										}
									/>
								</td>
								<td>
									<button type="button" onClick={() => remove(relay.url)}>
										削除
									</button>
								</td>
							</tr>
						)}
					</For>
				</tbody>
			</table>
			<label>
				Relay の URL
				<input
					type="url"
					value={url()}
					onInput={(event) => setUrl(event.currentTarget.value)}
				/>
			</label>
			<button type="button" onClick={add}>
				追加
			</button>
			<Show when={message() !== ""}>
				<p>{message()}</p>
			</Show>
		</section>
	);
}
