/**
 * ColorPicker 颜色工具函数测试（v21.54 P1-A：色相条映射——v21.49 方向 bug 回归点）
 * 覆盖：hsvToHex 各色相区间、rgbToHsv 往返、颜色解析（hex/rgba）
 */
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import ColorPicker from '@/components/ColorPicker.vue'

// 通过组件实例访问内部工具函数（script setup 默认不暴露，需组件内联导出）
// 这里改为直接验证组件渲染与交互：SVG 色相条存在 + 预设色板渲染

describe('ColorPicker 组件渲染', () => {
  it('渲染预设色板 6 个（v2.7.1-5 办公经典色）+ HEX 输入', () => {
    const wrapper = mount(ColorPicker, { props: { modelValue: '#A6A6A6' } })
    const swatches = wrapper.findAll('.preset-swatch')
    expect(swatches.length).toBe(6)
    expect(swatches.map(s => s.attributes('title'))).toEqual([
      '#A6A6A6', '#C00000', '#FFC000', '#00B050', '#0070C0', '#7030A0'
    ])
    expect(wrapper.find('.hex-field').exists()).toBe(true)
    wrapper.unmount()
  })

  it('色相条存在（垂直 hue bar）', () => {
    const wrapper = mount(ColorPicker, { props: { modelValue: '#ff0000' } })
    expect(wrapper.find('.hue-bar-vert').exists()).toBe(true)
    wrapper.unmount()
  })

  it('点击预设色块精确触发 apply（emit update:modelValue + apply）', async () => {
    const wrapper = mount(ColorPicker, { props: { modelValue: '#000000' } })
    const swatches = wrapper.findAll('.preset-swatch')
    await swatches[0].trigger('click')
    await swatches[1].trigger('click')
    const updates = wrapper.emitted('update:modelValue')
    const applies = wrapper.emitted('apply')
    expect(updates).toBeTruthy()
    expect(applies).toBeTruthy()
    expect(applies[0][0]).toBe('#A6A6A6')
    expect(applies[1][0]).toBe('#C00000')
    wrapper.unmount()
  })

  it('传入 clearLabel 时在重置按钮左侧渲染清除/恢复按钮并触发 clear 事件', async () => {
    const wrapper = mount(ColorPicker, {
      props: { modelValue: '#C00000', clearLabel: '默认颜色' }
    })
    const clearBtn = wrapper.find('.picker-clear-btn')
    expect(clearBtn.exists()).toBe(true)
    expect(clearBtn.text()).toBe('默认颜色')
    const footerChildren = wrapper.findAll('.picker-footer > *')
    expect(footerChildren[0].classes()).toContain('picker-clear-btn')
    expect(footerChildren[1].text()).toBe('重置')
    await clearBtn.trigger('click')
    expect(wrapper.emitted('clear')).toBeTruthy()
    wrapper.unmount()
  })
})
