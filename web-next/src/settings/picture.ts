import {onScopeDispose, ref, type Ref, watch} from 'vue'

/**
 * An address an `<img>` can show a picture's bytes at: empty while there
 * are none. The address is given back when the bytes are others, and when
 * whatever shows them goes away.
 */
export function usePictureAddress(bytes: () => Blob | undefined): Ref<string> {
	const address = ref('')
	const release = () => {
		if (address.value) {
			URL.revokeObjectURL(address.value)
			address.value = ''
		}
	}
	watch(bytes, now => {
		release()
		address.value = now ? URL.createObjectURL(now) : ''
	}, {immediate: true})
	onScopeDispose(release)
	return address
}
