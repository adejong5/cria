<template>
	<CMenu
		v-if="items.length"
		:label="`More for ${list.title}`"
		:items="items"
		align="end"
		@choose="act"
	/>
	<!-- Made when they are first wanted: most visits to a list change nothing about it. -->
	<ListDialog
		v-if="ever.edit"
		v-model:open="editing"
		:list="list"
		:tree="tree"
	/>
	<ShareListDialog
		v-if="ever.share"
		v-model:open="sharing"
		:list="list"
	/>
	<DepartmentsDialog
		v-if="ever.departments"
		v-model:open="storing"
		:list="list"
	/>
	<DeleteListDialog
		v-if="ever.delete"
		v-model:open="deleting"
		:node="node"
		@deleted="leave"
	/>
</template>

<script setup lang="ts">
import {computed, nextTick, reactive, ref} from 'vue'
import {useRouter} from 'vue-router'
import {useSession} from '@/auth/session'
import {CAN_ADMIN, CAN_WRITE, takesTasks, useLists} from '@/client/queries/lists'
import DepartmentsDialog from '@/components/departments/DepartmentsDialog.vue'
import DeleteListDialog from '@/components/lists/DeleteListDialog.vue'
import ListDialog from '@/components/lists/ListDialog.vue'
import ShareListDialog from '@/components/lists/ShareListDialog.vue'
import CMenu from '@/components/ui/CMenu.vue'
import {useArchiveList} from '@/lists/archive'
import {buildTree, findNode, type List, withoutInbox} from '@/lists/tree'

// What can be done with the list that is looked at, beside its name: the
// same as its menu in the list of lists has, without the moving, which
// needs the other lists in sight. A phone shows no list of lists beside a
// list, so this is where it is changed from there.

const props = defineProps<{list: List}>()

type Action = 'edit' | 'departments' | 'share' | 'archive' | 'delete'

const router = useRouter()
const {user} = useSession()
const lists = useLists()
const tree = computed(() => withoutInbox(buildTree(lists.data.value ?? []), user.value?.settings?.default_project_id))
const node = computed(() => findNode(tree.value, props.list.id))

const items = computed(() => {
	const may = props.list.max_permission ?? 0
	const all: {id: Action, label: string, danger?: boolean}[] = []
	if (may >= CAN_WRITE) {
		all.push({id: 'edit', label: 'Edit…'})
		if (takesTasks(props.list)) {
			all.push({id: 'departments', label: 'Departments…'})
		}
	}
	// Whoever sees a list may see who else does; sharing it takes the say over it.
	if (may >= CAN_ADMIN) {
		all.push({id: 'share', label: 'Share…'})
	} else if (props.list.is_shared) {
		all.push({id: 'share', label: 'Shared with…'})
	}
	if (may >= CAN_ADMIN) {
		all.push({id: 'archive', label: 'Archive'}, {id: 'delete', label: 'Delete…', danger: true})
	}
	return all
})

const editing = ref(false)
const sharing = ref(false)
const storing = ref(false)
const deleting = ref(false)
const ever = reactive({edit: false, share: false, departments: false, delete: false})
const archive = useArchiveList()

/** A list that is gone can't stay open: on to all the lists. */
function leave(): void {
	void router.replace({name: 'lists'})
}

/** Makes a dialog, and opens it once it is there: it fills itself in when it is opened. */
async function show(which: keyof typeof ever, open: {value: boolean}): Promise<void> {
	ever[which] = true
	await nextTick()
	open.value = true
}

function act(action: Action): void {
	switch (action) {
		case 'edit':
			void show('edit', editing)
			break
		case 'departments':
			void show('departments', storing)
			break
		case 'share':
			void show('share', sharing)
			break
		case 'archive':
			void archive(props.list).then(done => done && leave())
			break
		case 'delete':
			void show('delete', deleting)
			break
	}
}
</script>
