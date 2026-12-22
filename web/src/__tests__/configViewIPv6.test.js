/**
 * ConfigView.vue 公网 IPv6 监听开关与风险确认单元测试：
 * 1. 默认值展示为「关闭（仅 IPv4，推荐）」；
 * 2. 编辑弹窗展示明确安全风险提示；
 * 3. 从关闭切换到开启时，未勾选风险确认框禁止保存；勾选后正常调用 updateConfig('listen_ipv6', 'true')；
 * 4. 从开启切回关闭时，无需勾选确认，可直接保存关闭。
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { h } from 'vue'

vi.mock('@/api/config', () => ({
  getConfigs: vi.fn(),
  updateConfig: vi.fn()
}))

vi.mock('@/utils/message', () => ({
  message: {
    success: vi.fn(),
    error: vi.fn(),
    warning: vi.fn(),
    errorOnce: vi.fn()
  }
}))

const fetchPublicConfigMock = vi.fn().mockResolvedValue()
vi.mock('@/stores/config', () => ({
  useConfigStore: () => ({
    fetchPublicConfig: fetchPublicConfigMock
  })
}))

import ConfigView from '@/views/admin/ConfigView.vue'
import { getConfigs, updateConfig } from '@/api/config'
import { message } from '@/utils/message'

const ElButtonStub = {
  name: 'ElButton',
  props: {
    disabled: { type: Boolean, default: false },
    type: { type: String, default: '' },
    size: { type: String, default: '' }
  },
  emits: ['click'],
  setup(props, { slots, emit }) {
    return () => h('button', {
      disabled: props.disabled,
      'data-type': props.type,
      onClick: () => { if (!props.disabled) emit('click') }
    }, slots.default?.())
  }
}

const ElDialogStub = {
  name: 'ElDialog',
  props: {
    modelValue: { type: Boolean, default: false },
    title: { type: String, default: '' }
  },
  setup(props, { slots }) {
    return () => (props.modelValue
      ? h('div', { class: 'dialog-stub' }, [slots.default?.(), h('div', { class: 'dialog-footer' }, slots.footer?.())])
      : null)
  }
}

const ElSelectStub = {
  name: 'ElSelect',
  props: { modelValue: { type: String, default: '' } },
  emits: ['update:modelValue', 'change'],
  setup(props, { slots, emit }) {
    return () => h('select', {
      value: props.modelValue,
      onChange: (e) => {
        emit('update:modelValue', e.target.value)
        emit('change', e.target.value)
      }
    }, slots.default?.())
  }
}

const ElOptionStub = {
  name: 'ElOption',
  props: {
    label: { type: String, default: '' },
    value: { type: String, default: '' }
  },
  setup(props) {
    return () => h('option', { value: props.value }, props.label)
  }
}

const ElCheckboxStub = {
  name: 'ElCheckbox',
  props: { modelValue: { type: Boolean, default: false } },
  emits: ['update:modelValue'],
  setup(props, { slots, emit }) {
    return () => h('label', { class: 'checkbox-stub' }, [
      h('input', {
        type: 'checkbox',
        checked: props.modelValue,
        onChange: (e) => emit('update:modelValue', e.target.checked)
      }),
      slots.default?.()
    ])
  }
}

const ElInputStub = {
  name: 'ElInput',
  props: {
    modelValue: { type: [String, Number], default: '' },
    type: { type: String, default: 'text' },
    disabled: { type: Boolean, default: false }
  },
  emits: ['update:modelValue'],
  setup(props, { emit }) {
    return () => h(props.type === 'textarea' ? 'textarea' : 'input', {
      value: props.modelValue,
      disabled: props.disabled,
      onInput: (e) => emit('update:modelValue', e.target.value)
    })
  }
}

const ElTableStub = {
  name: 'ElTable',
  props: { data: { type: Array, default: () => [] } },
  setup(props, { slots }) {
    return () => h('div', { class: 'table-stub' }, props.data.map((row) =>
      h('div', { class: 'table-row', 'data-key': row.key }, slots.default?.().map((vnode) => {
        if (vnode.children && typeof vnode.children.default === 'function') {
          return h('span', vnode.children.default({ row }))
        }
        return h('span', row[vnode.props?.prop] ?? '')
      }))
    ))
  }
}

const ElTableColumnStub = {
  name: 'ElTableColumn',
  props: {
    prop: { type: String, default: '' },
    label: { type: String, default: '' }
  },
  setup() { return () => null }
}

const ElFormStub = {
  name: 'ElForm',
  setup(_, { slots }) { return () => h('form', slots.default?.()) }
}

const ElFormItemStub = {
  name: 'ElFormItem',
  props: { label: { type: String, default: '' } },
  setup(props, { slots }) {
    return () => h('div', { class: 'form-item' }, [h('span', props.label), slots.default?.()])
  }
}

const globalStubs = {
  'el-button': ElButtonStub,
  'el-dialog': ElDialogStub,
  'el-select': ElSelectStub,
  'el-option': ElOptionStub,
  'el-checkbox': ElCheckboxStub,
  'el-input': ElInputStub,
  'el-input-number': ElInputStub,
  'el-table': ElTableStub,
  'el-table-column': ElTableColumnStub,
  'el-form': ElFormStub,
  'el-form-item': ElFormItemStub
}

describe('ConfigView 公网 IPv6 监听开关', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1280 })
    updateConfig.mockResolvedValue({ data: { message: '配置更新成功' } })
    fetchPublicConfigMock.mockResolvedValue()
  })

  it('默认关闭展示清晰，开启前强制展示风险提示并要求勾选确认', async () => {
    getConfigs.mockResolvedValue({
      data: {
        configs: [
          {
            key: 'listen_ipv6',
            value: 'false',
            description: '公网 IPv6 端口监听（默认关闭，仅监听 IPv4）'
          }
        ]
      }
    })

    const wrapper = mount(ConfigView, { global: { stubs: globalStubs } })
    await flushPromises()

    expect(wrapper.text()).toContain('关闭（仅 IPv4，推荐）')

    // 点击编辑按钮打开弹窗
    await wrapper.find('.table-row[data-key="listen_ipv6"] button').trigger('click')
    expect(wrapper.find('.ipv6-risk-box').exists()).toBe(true)
    expect(wrapper.find('.ipv6-risk-box').text()).toContain('安全风险提示')
    expect(wrapper.find('.ipv6-risk-box').text()).toContain('公网 IPv6')

    // 未改为开启时，不显示风险确认勾选框
    expect(wrapper.find('input[type="checkbox"]').exists()).toBe(false)

    // 切换为开启：出现勾选框且保存按钮被禁用
    await wrapper.find('select').setValue('true')
    const checkbox = wrapper.find('input[type="checkbox"]')
    expect(checkbox.exists()).toBe(true)

    const saveBtn = wrapper.find('.dialog-footer button[data-type="primary"]')
    expect(saveBtn.attributes('disabled')).toBeDefined()
    await saveBtn.trigger('click')
    expect(updateConfig).not.toHaveBeenCalled()

    // 勾选确认后启用保存，提交 listen_ipv6=true
    await checkbox.setValue(true)
    expect(saveBtn.attributes('disabled')).toBeUndefined()
    await saveBtn.trigger('click')
    await flushPromises()

    expect(updateConfig).toHaveBeenCalledWith('listen_ipv6', 'true')
    expect(message.success).toHaveBeenCalledWith('已开启 IPv6 监听（实时生效）')
  })

  it('从开启状态切回关闭时无需勾选确认，可直接保存关闭', async () => {
    getConfigs.mockResolvedValue({
      data: {
        configs: [
          {
            key: 'listen_ipv6',
            value: 'true',
            description: '公网 IPv6 端口监听'
          }
        ]
      }
    })

    const wrapper = mount(ConfigView, { global: { stubs: globalStubs } })
    await flushPromises()

    expect(wrapper.text()).toContain('开启（已监听 IPv6）')

    await wrapper.find('.table-row[data-key="listen_ipv6"] button').trigger('click')
    await wrapper.find('select').setValue('false')

    expect(wrapper.find('input[type="checkbox"]').exists()).toBe(false)
    expect(wrapper.find('.ipv6-close-tip').exists()).toBe(true)

    const saveBtn = wrapper.find('.dialog-footer button[data-type="primary"]')
    expect(saveBtn.attributes('disabled')).toBeUndefined()
    await saveBtn.trigger('click')
    await flushPromises()

    expect(updateConfig).toHaveBeenCalledWith('listen_ipv6', 'false')
    expect(message.success).toHaveBeenCalledWith('已关闭 IPv6 监听（实时生效）')
  })
})
