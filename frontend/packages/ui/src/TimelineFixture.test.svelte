<script lang="ts">
	import { Timeline, TimelineItem } from './timeline';
</script>

<Timeline aria-label="Steps">
	<TimelineItem title="Sign in" status="complete" />
	<TimelineItem title="Create a passkey" status="current">
		<button>Continue</button>
	</TimelineItem>
	<TimelineItem title="Set a password" status="upcoming" />
	<TimelineItem title="Maintenance" time="Yesterday" datetime="2026-01-02" />
</Timeline>
