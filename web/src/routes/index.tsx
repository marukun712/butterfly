import Blobs from "../components/Blobs";
import Build from "../components/Build";
import Records from "../components/Records";
import Relays from "../components/Relays";
import Signing from "../components/Signing";

export default function Admin() {
	return (
		<main>
			<h1>butterfly</h1>
			<Records />
			<Blobs />
			<Signing />
			<Build />
			<Relays />
		</main>
	);
}
